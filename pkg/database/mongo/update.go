/*
 * Copyright 2024 InfAI (CC SES)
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

package mongo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/SENERGY-Platform/models/go/models"
	"github.com/SENERGY-Platform/permissions-v2/pkg/audit"
	"github.com/SENERGY-Platform/permissions-v2/pkg/model"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func (this *Database) SetResource(ctx context.Context, r model.Resource, t time.Time, synced bool) (err error) {
	if ctx == nil {
		ctx, _ = getTimeoutContext()
	}
	return this.SetPermissions(ctx, r.TopicId, r.Id, r.ResourcePermissions, t, synced)
}

func (this *Database) DeleteResource(ctx context.Context, topicId string, id string) error {
	if ctx == nil {
		ctx, _ = getTimeoutContext()
	}
	_, err := this.permissionsCollection().DeleteMany(ctx, bson.M{PermissionsEntryBson.TopicId: topicId, PermissionsEntryBson.Id: id})
	return err
}

func (this *Database) DeleteResources(ctx context.Context, topicId string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if ctx == nil {
		ctx, _ = getTimeoutContext()
	}
	_, err := this.permissionsCollection().DeleteMany(ctx, bson.M{
		PermissionsEntryBson.TopicId: topicId,
		PermissionsEntryBson.Id:      bson.M{"$in": ids},
	})
	return err
}

// MarkResourceAsSynced marks the entry as synced and removes its audit data, but only if it still has the given
// timestamp. A newer change that has not been published yet keeps its unsynced state.
func (this *Database) MarkResourceAsSynced(ctx context.Context, topicId string, id string, timestamp time.Time) error {
	if ctx == nil {
		ctx, _ = getTimeoutContext()
	}
	_, err := this.permissionsCollection().UpdateOne(ctx, bson.M{
		PermissionsEntryBson.TopicId:  topicId,
		PermissionsEntryBson.Id:       id,
		PermissionsEntryTimestampBson: timestamp.UnixMilli(),
	}, bson.M{"$set": bson.M{PermissionsEntrySyncedBson: true}, "$unset": bson.M{PermissionsEntrySyncAuditBson: ""}})
	return err
}

func (this *Database) ListUnsyncedResources(ctx context.Context) (result []model.Resource, err error) {
	entries, err := this.listUnsyncedEntries(ctx)
	if err != nil {
		return nil, err
	}
	for _, element := range entries {
		result = append(result, element.ToResource())
	}
	return result, nil
}

// ListUnsyncedResourcesWithAudit returns the unsynced resources together with the audit data stored by SetResourceWithAudit.
// Resources without stored audit data (e.g. written by SetResource) have a zero audit.Publish.
func (this *Database) ListUnsyncedResourcesWithAudit(ctx context.Context) (result []audit.Unsynced, err error) {
	entries, err := this.listUnsyncedEntries(ctx)
	if err != nil {
		return nil, err
	}
	for _, element := range entries {
		unsynced := audit.Unsynced{Resource: element.ToResource(), Timestamp: time.UnixMilli(element.Timestamp)}
		if element.SyncAudit != nil {
			if element.SyncAudit.Audit != "" {
				unsynced.Audit = &models.AuditInfo{}
				err = json.Unmarshal([]byte(element.SyncAudit.Audit), unsynced.Audit)
				if err != nil {
					return nil, fmt.Errorf("unable to decode stored audit of %v/%v: %w", element.TopicId, element.Id, err)
				}
			}
			if len(element.SyncAudit.Previous) > 0 {
				previous := PermissionsEntry{}
				err = bson.Unmarshal(element.SyncAudit.Previous, &previous)
				if err != nil {
					return nil, fmt.Errorf("unable to decode stored previous state of %v/%v: %w", element.TopicId, element.Id, err)
				}
				previousResource := previous.ToResource()
				unsynced.Previous = &previousResource.ResourcePermissions
			}
		}
		result = append(result, unsynced)
	}
	return result, nil
}

func (this *Database) listUnsyncedEntries(ctx context.Context) (result []PermissionsEntry, err error) {
	if ctx == nil {
		ctx, _ = getTimeoutContext()
	}
	opt := options.Find()
	opt.SetSort(bson.D{{PermissionsEntryBson.Id, 1}})
	cursor, err := this.permissionsCollection().Find(ctx, bson.M{
		PermissionsEntrySyncedBson:    false,
		PermissionsEntryTimestampBson: bson.M{"$lt": time.Now().Add(-1 * this.config.SyncAgeLimit.GetDuration()).UnixMilli()},
	}, opt)
	if err != nil {
		return result, err
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		element := PermissionsEntry{}
		err = cursor.Decode(&element)
		if err != nil {
			return nil, err
		}
		result = append(result, element)
	}
	err = cursor.Err()
	return result, err
}

func (this *Database) SetPermissions(ctx context.Context, topic string, id string, permissions model.ResourcePermissions, t time.Time, synced bool) (err error) {
	if ctx == nil {
		ctx, _ = getTimeoutContext()
	}
	element := newPermissionsEntry(topic, id, permissions, t, synced)
	_, err = this.permissionsCollection().ReplaceOne(ctx, bson.M{PermissionsEntryBson.TopicId: element.TopicId, PermissionsEntryBson.Id: element.Id}, element, options.Replace().SetUpsert(true))
	return err
}

func newPermissionsEntry(topic string, id string, permissions model.ResourcePermissions, t time.Time, synced bool) PermissionsEntry {
	element := PermissionsEntry{
		Timestamp:     t.UnixMilli(),
		Synced:        synced,
		TopicId:       topic,
		Id:            id,
		AdminUsers:    []string{},
		AdminGroups:   []string{},
		AdminRoles:    []string{},
		ReadUsers:     []string{},
		ReadGroups:    []string{},
		ReadRoles:     []string{},
		WriteUsers:    []string{},
		WriteGroups:   []string{},
		WriteRoles:    []string{},
		ExecuteUsers:  []string{},
		ExecuteGroups: []string{},
		ExecuteRoles:  []string{},
	}
	element.setResourcePermissions(permissions)
	return element
}

// SetResourceWithAudit behaves like SetResource and additionally returns the permissions stored before the call
// (nil if the resource did not exist). If synced is false, the audit info and the previous permissions are stored
// with the resource, to be published unchanged by a later retry.
// Reading the previous state, replacing the entry and storing it as audit data is one atomic update. Concurrent calls
// for the same resource are serialised by the database: each gets the state written by its predecessor, there are no
// conflicts and the last write wins.
func (this *Database) SetResourceWithAudit(ctx context.Context, r model.Resource, t time.Time, synced bool, info models.AuditInfo) (previous *model.ResourcePermissions, err error) {
	if ctx == nil {
		ctx, _ = getTimeoutContext()
	}
	element := newPermissionsEntry(r.TopicId, r.Id, r.ResourcePermissions, t, synced)
	replacement, err := bson.Marshal(element)
	if err != nil {
		return nil, err
	}

	var syncAudit interface{} = "$$REMOVE"
	if !synced {
		auditJson, err := json.Marshal(info)
		if err != nil {
			return nil, err
		}
		syncAudit = bson.M{
			"audit": bson.M{"$literal": string(auditJson)},
			// the replaced entry without _id and sync_audit, as stored; a document created by this upsert is
			// not returned (ReturnDocument Before), so $$ROOT is only evaluated for existing entries
			"previous": bson.M{"$arrayToObject": bson.M{"$filter": bson.M{
				"input": bson.M{"$objectToArray": "$$ROOT"},
				"cond":  bson.M{"$not": bson.A{bson.M{"$in": bson.A{"$$this.k", bson.A{"_id", PermissionsEntrySyncAuditBson}}}}},
			}}},
		}
	}
	pipeline := mongo.Pipeline{{{Key: "$replaceWith", Value: bson.M{"$mergeObjects": bson.A{
		bson.M{"$literal": bson.Raw(replacement)},
		bson.M{PermissionsEntrySyncAuditBson: syncAudit},
	}}}}}

	filter := bson.M{PermissionsEntryBson.TopicId: r.TopicId, PermissionsEntryBson.Id: r.Id}
	result := this.permissionsCollection().FindOneAndUpdate(ctx, filter, pipeline,
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.Before))
	old := PermissionsEntry{}
	err = result.Decode(&old)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil //created by this call
	}
	if err != nil {
		return nil, err
	}
	oldResource := old.ToResource()
	return &oldResource.ResourcePermissions, nil
}

func (this *PermissionsEntry) setResourcePermissions(permissions model.ResourcePermissions) {
	for group, permission := range permissions.GroupPermissions {
		if permission.Administrate {
			this.AdminGroups = append(this.AdminGroups, group)
		}
		if permission.Execute {
			this.ExecuteGroups = append(this.ExecuteGroups, group)
		}
		if permission.Write {
			this.WriteGroups = append(this.WriteGroups, group)
		}
		if permission.Read {
			this.ReadGroups = append(this.ReadGroups, group)
		}
	}
	for role, permission := range permissions.RolePermissions {
		if permission.Administrate {
			this.AdminRoles = append(this.AdminRoles, role)
		}
		if permission.Execute {
			this.ExecuteRoles = append(this.ExecuteRoles, role)
		}
		if permission.Write {
			this.WriteRoles = append(this.WriteRoles, role)
		}
		if permission.Read {
			this.ReadRoles = append(this.ReadRoles, role)
		}
	}
	for user, permission := range permissions.UserPermissions {
		if permission.Administrate {
			this.AdminUsers = append(this.AdminUsers, user)
		}
		if permission.Execute {
			this.ExecuteUsers = append(this.ExecuteUsers, user)
		}
		if permission.Write {
			this.WriteUsers = append(this.WriteUsers, user)
		}
		if permission.Read {
			this.ReadUsers = append(this.ReadUsers, user)
		}
	}
}
