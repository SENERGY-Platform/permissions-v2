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

package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SENERGY-Platform/permissions-v2/pkg/configuration"
	"github.com/SENERGY-Platform/permissions-v2/pkg/model"
)

type requestIdCapturingController struct {
	Controller
	requestId string
}

func (this *requestIdCapturingController) SetPermissionContext(ctx context.Context, token string, topicId string, id string, permissions model.ResourcePermissions) (model.ResourcePermissions, error, int) {
	this.requestId = model.RequestIdFromContext(ctx)
	return permissions, nil, http.StatusOK
}

func TestSetPermissionPassesRequestIdHeaderToController(t *testing.T) {
	for name, tc := range map[string]struct{ header, expected string }{
		"valid header is passed":        {"my-request-1", "my-request-1"},
		"missing header stays empty":    {"", ""},
		"invalid header is not passed":  {"bad id\nwith newline", ""},
		"overlong header is not passed": {strings.Repeat("a", 129), ""},
	} {
		t.Run(name, func(t *testing.T) {
			ctrl := &requestIdCapturingController{}
			router := http.NewServeMux()
			(&PermissionsManagementEndpoints{}).SetPermission(configuration.Config{}, router, ctrl)

			req := httptest.NewRequest(http.MethodPut, "/manage/topic/id", strings.NewReader(`{}`))
			req.Header.Set("Authorization", "Bearer x")
			if tc.header != "" {
				req.Header[model.RequestIdHeader] = []string{tc.header}
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatal(rec.Code, rec.Body.String())
			}
			if ctrl.requestId != tc.expected {
				t.Errorf("got %q, expected %q", ctrl.requestId, tc.expected)
			}
		})
	}
}
