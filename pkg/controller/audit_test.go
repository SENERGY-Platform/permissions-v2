/*
 * Copyright 2026 InfAI (CC SES)
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *    http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package controller

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/SENERGY-Platform/models/go/models"
	"github.com/SENERGY-Platform/permissions-v2/pkg/configuration"
	"github.com/SENERGY-Platform/permissions-v2/pkg/database"
	"github.com/SENERGY-Platform/permissions-v2/pkg/model"
	"github.com/SENERGY-Platform/permissions-v2/pkg/tests/docker"
)

const testAdminSub = "dd69ea0d-f553-4336-80f3-7f4567f85c7b"

func userPerms(user string) model.ResourcePermissions {
	return model.ResourcePermissions{
		UserPermissions:  map[string]model.PermissionsMap{user: {Administrate: true}},
		GroupPermissions: map[string]model.PermissionsMap{},
		RolePermissions:  map[string]model.PermissionsMap{},
	}
}

func setupAuditTest(t *testing.T) (ctrl *Controller, producer *MockProducer) {
	wg := &sync.WaitGroup{}
	t.Cleanup(wg.Wait)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	config, err := configuration.Load("../../config.json")
	if err != nil {
		t.Fatal(err)
	}
	config.DevNotifierUrl = ""
	config.SyncAgeLimit.SetDuration(time.Second)
	dockerPort, _, err := docker.MongoDB(ctx, wg)
	if err != nil {
		t.Fatal(err)
	}
	config.MongoUrl = "mongodb://localhost:" + dockerPort
	db, err := database.New(config)
	if err != nil {
		t.Fatal(err)
	}
	producer = &MockProducer{Produced: map[string]map[string][]model.ResourcePermissions{}}
	ctrl, err = NewWithDependencies(ctx, config, db, producer)
	if err != nil {
		t.Fatal(err)
	}
	_, err, _ = ctrl.SetTopic(TestAdminToken, model.Topic{Id: "a", PublishToKafkaTopic: "b"})
	if err != nil {
		t.Fatal(err)
	}
	return ctrl, producer
}

func TestSetPermissionPublishesAuditAndPrevious(t *testing.T) {
	ctrl, producer := setupAuditTest(t)

	t.Run("new resource has audit but no previous", func(t *testing.T) {
		ctx := model.ContextWithRequestId(context.Background(), "req-1")
		_, err, _ := ctrl.SetPermissionContext(ctx, TestAdminToken, "a", "r1", userPerms("u1"))
		if err != nil {
			t.Fatal(err)
		}
		if len(producer.Messages) != 1 {
			t.Fatal(producer.Messages)
		}
		msg := producer.Messages[0]
		if msg.Previous != nil {
			t.Error("expected no previous for a new resource", msg.Previous)
		}
		if msg.Audit == nil || msg.Audit.Actor.Id != testAdminSub || msg.Audit.Actor.Name != "sepl" || msg.Audit.Actor.Type != models.AuditActorUser || msg.Audit.Actor.Client != "frontend" {
			t.Errorf("unexpected audit %#v", msg.Audit)
		}
		if msg.Audit != nil && msg.Audit.RequestId != "req-1" {
			t.Error("expected request id from context", msg.Audit.RequestId)
		}
	})

	t.Run("update carries previous rights and a generated request id", func(t *testing.T) {
		_, err, _ := ctrl.SetPermissionContext(context.Background(), TestAdminToken, "a", "r1", userPerms("u2"))
		if err != nil {
			t.Fatal(err)
		}
		if len(producer.Messages) != 2 {
			t.Fatal(producer.Messages)
		}
		msg := producer.Messages[1]
		if msg.Previous == nil || !reflect.DeepEqual(msg.Previous.UserPermissions, userPerms("u1").UserPermissions) {
			t.Errorf("unexpected previous %#v", msg.Previous)
		}
		if msg.Audit == nil || msg.Audit.RequestId == "" || msg.Audit.RequestId == "req-1" {
			t.Errorf("expected generated request id, got %#v", msg.Audit)
		}
	})
}

func TestRetryKeepsAuditAndPrevious(t *testing.T) {
	ctrl, producer := setupAuditTest(t)

	_, err, _ := ctrl.SetPermission(TestAdminToken, "a", "r1", userPerms("u1"))
	if err != nil {
		t.Fatal(err)
	}

	producer.Err = errors.New("publish failed")
	ctx := model.ContextWithRequestId(context.Background(), "req-retry")
	_, err, _ = ctrl.SetPermissionContext(ctx, TestAdminToken, "a", "r1", userPerms("u2"))
	if err != nil {
		t.Fatal(err)
	}
	if len(producer.Messages) != 1 {
		t.Fatal("publish should have failed", producer.Messages)
	}

	time.Sleep(1500 * time.Millisecond) // SyncAgeLimit
	producer.Err = nil
	if err = ctrl.RetryPublishOfUnsyncedResources(); err != nil {
		t.Fatal(err)
	}
	if len(producer.Messages) != 2 {
		t.Fatal(producer.Messages)
	}
	msg := producer.Messages[1]
	if msg.Audit == nil || msg.Audit.RequestId != "req-retry" || msg.Audit.Actor.Id != testAdminSub {
		t.Errorf("retry lost audit: %#v", msg.Audit)
	}
	if msg.Previous == nil || !reflect.DeepEqual(msg.Previous.UserPermissions, userPerms("u1").UserPermissions) {
		t.Errorf("retry lost previous: %#v", msg.Previous)
	}

	t.Run("audit is cleared after sync", func(t *testing.T) {
		list, err := ctrl.db.ListUnsyncedResourcesWithAudit(nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 0 {
			t.Error(list)
		}
	})
}

func TestRetryOfRecordWithoutStoredAuditUsesSystemActor(t *testing.T) {
	ctrl, producer := setupAuditTest(t)
	// written without audit, as by versions before audit data was stored
	err := ctrl.db.SetResource(nil, model.Resource{Id: "old", TopicId: "a", ResourcePermissions: userPerms("u1")}, time.Now().Add(-time.Hour), false)
	if err != nil {
		t.Fatal(err)
	}
	if err = ctrl.RetryPublishOfUnsyncedResources(); err != nil {
		t.Fatal(err)
	}
	if len(producer.Messages) != 1 || producer.Messages[0].Audit == nil || producer.Messages[0].Audit.Actor.Type != models.AuditActorSystem || producer.Messages[0].Audit.Cause != models.AuditCauseResync || producer.Messages[0].Previous != nil {
		t.Errorf("%#v", producer.Messages)
	}
}
