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

package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"time"

	"github.com/SENERGY-Platform/models/go/models"
	"github.com/SENERGY-Platform/permissions-v2/pkg/controller/idmodifier"
	"github.com/SENERGY-Platform/permissions-v2/pkg/model"
	"github.com/SENERGY-Platform/service-commons/pkg/jwt"
)

func (this *Controller) AdminListResourceIds(tokenStr string, topicId string, options model.ListOptions) (ids []string, err error, code int) {
	return this.AdminListResourceIdsContext(context.TODO(), tokenStr, topicId, options)
}

func (this *Controller) AdminListResourceIdsContext(ctx context.Context, tokenStr string, topicId string, options model.ListOptions) (ids []string, err error, code int) {
	token, err := jwt.Parse(tokenStr)
	if err != nil {
		return ids, err, http.StatusUnauthorized
	}
	if !token.IsAdmin() {
		return ids, errors.New("only admins may use this method"), http.StatusUnauthorized
	}
	ids, err = this.db.AdminListResourceIds(this.getTimeoutContext(ctx), topicId, options)
	if err != nil {
		code = http.StatusInternalServerError
	} else {
		code = http.StatusOK
	}
	return ids, err, code
}

func (this *Controller) ListAccessibleResourceIds(tokenStr string, topicId string, options model.ListOptions, permission ...model.Permission) (ids []string, err error, code int) {
	return this.ListAccessibleResourceIdsContext(context.TODO(), tokenStr, topicId, options, permission...)
}

func (this *Controller) ListAccessibleResourceIdsContext(ctx context.Context, tokenStr string, topicId string, options model.ListOptions, permission ...model.Permission) (ids []string, err error, code int) {
	token, err := jwt.Parse(tokenStr)
	if err != nil {
		return ids, err, http.StatusUnauthorized
	}
	access, err, code := this.CheckTopicDefaultPermissionContext(ctx, token, topicId, permission)
	if err != nil {
		return ids, err, code
	}
	if access {
		ids, err = this.db.AdminListResourceIds(this.getTimeoutContext(ctx), topicId, options)
	} else {
		ids, err = this.db.ListResourceIdsByPermissions(this.getTimeoutContext(ctx), topicId, token.GetUserId(), token.GetRoles(), token.GetGroups(), options, permission...)
	}
	if err != nil {
		code = http.StatusInternalServerError
	} else {
		code = http.StatusOK
	}
	return ids, err, code
}

func (this *Controller) ListResourcesWithAdminPermission(tokenStr string, topicId string, options model.ListOptions) (result []model.Resource, err error, code int) {
	return this.ListResourcesWithAdminPermissionContext(context.TODO(), tokenStr, topicId, options)
}

func (this *Controller) ListResourcesWithAdminPermissionContext(ctx context.Context, tokenStr string, topicId string, options model.ListOptions) (result []model.Resource, err error, code int) {
	token, err := jwt.Parse(tokenStr)
	if err != nil {
		return result, err, http.StatusUnauthorized
	}

	access, err, code := this.CheckTopicDefaultPermissionContext(ctx, token, topicId, model.PermissionList{model.Administrate})
	if err != nil {
		return result, err, code
	}
	if access {
		result, err = this.db.AdminListResources(this.getTimeoutContext(ctx), topicId, options)
	} else {
		result, err = this.db.ListResourcesByPermissions(this.getTimeoutContext(ctx), topicId, token.GetUserId(), token.GetRoles(), token.GetGroups(), options, model.Administrate)
	}

	if err != nil {
		code = http.StatusInternalServerError
	} else {
		code = http.StatusOK
	}
	return result, err, code
}

func (this *Controller) RemoveResource(tokenStr string, topicId string, id string) (err error, code int) {
	return this.RemoveResourceContext(context.TODO(), tokenStr, topicId, id)
}

func (this *Controller) RemoveResourceContext(ctx context.Context, tokenStr string, topicId string, id string) (err error, code int) {
	token, err := jwt.Parse(tokenStr)
	if err != nil {
		return err, http.StatusUnauthorized
	}

	access := token.IsAdmin()
	if !access {
		return errors.New("access denied: only admin roles may delete resources"), http.StatusForbidden
	}

	err = this.db.DeleteResource(this.getTimeoutContext(ctx), topicId, id)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

func (this *Controller) RemoveResources(tokenStr string, topicId string, ids []string) (err error, code int) {
	return this.RemoveResourcesContext(context.TODO(), tokenStr, topicId, ids)
}

func (this *Controller) RemoveResourcesContext(ctx context.Context, tokenStr string, topicId string, ids []string) (err error, code int) {
	token, err := jwt.Parse(tokenStr)
	if err != nil {
		return err, http.StatusUnauthorized
	}

	access := token.IsAdmin()
	if !access {
		return errors.New("access denied: only admin roles may delete resources"), http.StatusForbidden
	}

	err = this.db.DeleteResources(this.getTimeoutContext(ctx), topicId, ids)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

func (this *Controller) GetResource(tokenStr string, topicId string, id string) (result model.Resource, err error, code int) {
	return this.GetResourceContext(context.TODO(), tokenStr, topicId, id)
}

func (this *Controller) GetResourceContext(ctx context.Context, tokenStr string, topicId string, id string) (result model.Resource, err error, code int) {
	token, err := jwt.Parse(tokenStr)
	if err != nil {
		return result, err, http.StatusUnauthorized
	}
	pureId, _ := idmodifier.SplitModifier(id)

	access, err, code := this.CheckTopicDefaultPermissionContext(ctx, token, topicId, model.PermissionList{model.Administrate})
	if err != nil {
		return result, err, code
	}

	result, err = this.db.GetResource(this.getTimeoutContext(ctx), topicId, pureId, model.GetOptions{
		CheckPermission: !access, //admins may access without stored permission
		UserId:          token.GetUserId(),
		RoleIds:         token.GetRoles(),
		GroupIds:        token.GetGroups(),
		Permissions:     model.PermissionList{model.Administrate},
	})
	if errors.Is(err, model.PermissionCheckFailed) {
		return result, errors.New("access denied"), http.StatusForbidden
	}
	if errors.Is(err, model.ErrNotFound) {
		return result, err, http.StatusNotFound
	}
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	result.Id = id
	return result, nil, http.StatusOK
}

func (this *Controller) SetPermission(tokenStr string, topicId string, id string, permissions model.ResourcePermissions) (result model.ResourcePermissions, err error, code int) {
	return this.SetPermissionContext(context.TODO(), tokenStr, topicId, id, permissions)
}

func (this *Controller) SetPermissionContext(ctx context.Context, tokenStr string, topicId string, id string, permissions model.ResourcePermissions) (result model.ResourcePermissions, err error, code int) {
	token, err := jwt.Parse(tokenStr)
	if err != nil {
		return result, err, http.StatusUnauthorized
	}

	topic, exists, err := this.db.GetTopic(this.getTimeoutContext(ctx), topicId)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !exists {
		return result, errors.New("unknown topic"), http.StatusNotFound
	}

	access, err := this.checkTopicDefaultPermission(token, topic, model.PermissionList{model.Administrate})
	if err != nil {
		return result, err, http.StatusInternalServerError
	}

	pureId, _ := idmodifier.SplitModifier(id)
	if !access {
		access, err := this.db.CheckResourcePermissions(this.getTimeoutContext(ctx), topicId, pureId, token.GetUserId(), token.GetRoles(), token.GetGroups(), model.Administrate)
		if err != nil {
			return result, err, http.StatusInternalServerError
		}
		if !access {
			return result, errors.New("access denied"), http.StatusForbidden
		}
	}

	if !permissions.Valid() {
		return result, errors.New("invalid permissions"), http.StatusBadRequest
	}
	permissions, err, code = this.checkEditPermissionWithContext(ctx, token, topic.Id, id, permissions)
	if err != nil {
		return result, err, code
	}

	err = this.setPermission(ctx, topic, model.Resource{
		Id:                  pureId,
		TopicId:             topic.Id,
		ResourcePermissions: permissions,
	}, this.newAuditInfo(ctx, tokenStr))
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	return permissions, nil, http.StatusOK
}

func (this *Controller) setPermission(ctx context.Context, topic model.Topic, resource model.Resource, auditInfo models.AuditInfo) (err error) {
	publish := topic.PublishToKafkaTopic != "" && topic.PublishToKafkaTopic != "-"

	// audit info and previous permissions are stored with the resource, so that the retry loop publishes them unchanged
	timestamp := time.Now()
	previous, err := this.db.SetResourceWithAudit(this.getTimeoutContext(ctx), resource, timestamp, !publish, auditInfo)
	if err != nil {
		return err
	}

	if publish {
		err = this.publishPermission(ctx, topic, resource.Id, resource.ResourcePermissions, &auditInfo, previous)
		if err != nil {
			this.config.GetLogger().WarnContext(ctx, "unable to publish permissions update", "topic", topic.PublishToKafkaTopic)
			this.notifyError(fmt.Errorf("unable to publish permissions update to %v; publish will be retried", topic.PublishToKafkaTopic))
			return nil
		} else {
			err = this.db.MarkResourceAsSynced(this.getTimeoutContext(ctx), topic.Id, resource.Id, timestamp)
			if err != nil {
				this.config.GetLogger().WarnContext(ctx, "unable to mark resource as synced", "topicId", topic.Id, "resourceId", resource.Id)
			}
		}
	}
	return err
}

func (this *Controller) checkEditPermission(token jwt.Token, topicId string, id string, permissions model.ResourcePermissions) (permissionsWithMissingApplied model.ResourcePermissions, err error, code int) {
	return this.checkEditPermissionWithContext(context.TODO(), token, topicId, id, permissions)
}

func (this *Controller) checkEditPermissionWithContext(ctx context.Context, token jwt.Token, topicId string, id string, permissions model.ResourcePermissions) (permissionsWithMissingApplied model.ResourcePermissions, err error, code int) {
	if token.IsAdmin() {
		return permissions, nil, http.StatusOK
	}
	// the resource is stored under its id without modifier, see SetPermissionContext
	pureId, _ := idmodifier.SplitModifier(id)
	current, err := this.db.GetResource(this.getTimeoutContext(ctx), topicId, pureId, model.GetOptions{})
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return permissions, err, http.StatusInternalServerError
	}

	// The stored entry is replaced by the requested one: a nil map removes every group, and a missing entry stores
	// the same as an all-false one, so comparing the zero-defaulted lookups matches what will be stored.
	for _, group := range slices.Sorted(maps.Keys(this.config.RestrictedGroupGranters.Granters)) {
		if current.GroupPermissions[group] != permissions.GroupPermissions[group] && !slices.Contains(this.config.RestrictedGroupGranters.Granters[group], token.GetUserId()) {
			return permissions, fmt.Errorf("access denied: only configured users may add, change or remove the permissions of group '%v'", group), http.StatusForbidden
		}
	}

	if permissions.RolePermissions == nil && current.RolePermissions != nil {
		permissions.RolePermissions = current.RolePermissions
	}

	if current.RolePermissions == nil {
		current.RolePermissions = map[string]model.PermissionsMap{}
	}
	if permissions.RolePermissions == nil {
		permissions.RolePermissions = map[string]model.PermissionsMap{}
	}

	if this.config.OnlyAdminsMayEditRolePermissions && !token.IsAdmin() && !reflect.DeepEqual(current.RolePermissions, permissions.RolePermissions) {
		return permissions, errors.New("only admins may edit role permissions"), http.StatusForbidden
	}

	if current.UserPermissions == nil {
		current.UserPermissions = map[string]model.PermissionsMap{}
	}
	if current.GroupPermissions == nil {
		current.GroupPermissions = map[string]model.PermissionsMap{}
	}
	addedUsers := []string{}
	addedGroups := []string{}
	for user, _ := range permissions.UserPermissions {
		if _, ok := current.UserPermissions[user]; !ok {
			addedUsers = append(addedUsers, user)
		}
	}
	for group, _ := range permissions.GroupPermissions {
		if _, ok := current.GroupPermissions[group]; !ok {
			addedGroups = append(addedGroups, group)
		}
	}
	for _, group := range addedGroups {
		if !token.HasGroup(group) {
			return permissions, fmt.Errorf("requesting user not in added group '%v'", group), http.StatusBadRequest
		}
	}
	if len(addedUsers) > 0 && this.config.UserManagementUrl != "" && this.config.UserManagementUrl != "-" {
		usersInSameGroup, err := this.getUsersInSameGroup(token)
		if err != nil {
			return permissions, err, http.StatusInternalServerError
		}
		for _, addedUser := range addedUsers {
			if !slices.ContainsFunc(usersInSameGroup, func(user User) bool {
				return user.Id == addedUser
			}) {
				return permissions, fmt.Errorf("added user '%v' not in the same group as the requesting user", addedUser), http.StatusBadRequest
			}
		}
	}

	return permissions, nil, http.StatusOK
}

type User struct {
	Id   string `json:"id"`
	Name string `json:"username"`
}

func (this *Controller) getUsersInSameGroup(token jwt.Token) (users []User, err error) {
	req, err := http.NewRequest("GET", this.config.UserManagementUrl+"/user-list", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", token.Jwt())
	client := &http.Client{
		Timeout: time.Minute,
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("error in user-management /user-list request: %v %v", resp.StatusCode, string(msg))
	}
	err = json.NewDecoder(resp.Body).Decode(&users)
	if err != nil {
		return nil, fmt.Errorf("error while decoding user-management /user-list response: %w", err)
	}
	return users, nil
}
