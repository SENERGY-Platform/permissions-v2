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

package database

import (
	"context"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/SENERGY-Platform/permissions-v2/pkg/configuration"
	"github.com/SENERGY-Platform/permissions-v2/pkg/database/mock"
	"github.com/SENERGY-Platform/permissions-v2/pkg/model"
	"github.com/SENERGY-Platform/permissions-v2/pkg/tests/docker"
)

// SNRGY-4345: every list restricted by ListOptions.Ids answers only those ids, in mongo and in the
// mock that NewTestClient hands to the consumers' tests alike
func TestListsHonourIds(t *testing.T) {
	wg := &sync.WaitGroup{}
	defer wg.Wait()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	config, err := configuration.Load("../../config.json")
	if err != nil {
		t.Fatal(err)
	}
	port, _, err := docker.MongoDB(ctx, wg)
	if err != nil {
		t.Fatal(err)
	}
	config.MongoUrl = "mongodb://localhost:" + port
	mongoDb, err := New(config)
	if err != nil {
		t.Fatal(err)
	}

	for name, db := range map[string]Database{"mongo": mongoDb, "mock": mock.New()} {
		t.Run(name, func(t *testing.T) {
			for _, topic := range []string{"t1", "t2"} {
				if err := db.SetTopic(ctx, model.Topic{Id: topic}); err != nil {
					t.Fatal(err)
				}
			}
			for _, id := range []string{"r1", "r2", "r3"} {
				err := db.SetResource(ctx, model.Resource{Id: id, TopicId: "t1", ResourcePermissions: model.ResourcePermissions{
					UserPermissions: map[string]model.PermissionsMap{"u1": {Read: true, Write: true, Execute: true, Administrate: true}},
				}}, time.Now(), true)
				if err != nil {
					t.Fatal(err)
				}
			}

			cases := []struct {
				name     string
				ids      []string
				expected []string
			}{
				{"nil restricts nothing", nil, []string{"r1", "r2", "r3"}},
				{"ids restrict", []string{"r1", "r3", "unknown"}, []string{"r1", "r3"}},
				{"empty matches nothing", []string{}, []string{}},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					options := model.ListOptions{Ids: tc.ids}
					check := func(method string, ids []string, err error) {
						t.Helper()
						if err != nil {
							t.Fatalf("%v: %v", method, err)
						}
						if ids == nil {
							ids = []string{}
						}
						slices.Sort(ids)
						if !reflect.DeepEqual(ids, tc.expected) {
							t.Errorf("%v: %v, expected %v", method, ids, tc.expected)
						}
					}

					ids, err := db.ListResourceIdsByPermissions(ctx, "t1", "u1", []string{}, []string{}, options, model.Read)
					check("ListResourceIdsByPermissions", ids, err)

					ids, err = db.AdminListResourceIds(ctx, "t1", options)
					check("AdminListResourceIds", ids, err)

					resources, err := db.AdminListResources(ctx, "t1", options)
					ids = nil
					for _, r := range resources {
						ids = append(ids, r.Id)
					}
					check("AdminListResources", ids, err)
				})
			}

			topics, err := db.ListTopics(ctx, model.ListOptions{Ids: []string{"t2"}})
			if err != nil {
				t.Fatal(err)
			}
			if len(topics) != 1 || topics[0].Id != "t2" {
				t.Errorf("ListTopics restricted to t2: %v", topics)
			}
		})
	}
}
