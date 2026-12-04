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

package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
)

// testUserToken is an unsigned token of the user "testOwner" with the role "user"
const testUserToken = `Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJqdGkiOiIwOGM0N2E4OC0yYzc5LTQyMGYtODEwNC02NWJkOWViYmU0MWUiLCJleHAiOjE1NDY1MDcyMzMsIm5iZiI6MCwiaWF0IjoxNTQ2NTA3MTczLCJpc3MiOiJodHRwOi8vbG9jYWxob3N0OjgwMDEvYXV0aC9yZWFsbXMvbWFzdGVyIiwiYXVkIjoiZnJvbnRlbmQiLCJzdWIiOiJ0ZXN0T3duZXIiLCJ0eXAiOiJCZWFyZXIiLCJhenAiOiJmcm9udGVuZCIsIm5vbmNlIjoiOTJjNDNjOTUtNzViMC00NmNmLTgwYWUtNDVkZDk3M2I0YjdmIiwiYXV0aF90aW1lIjoxNTQ2NTA3MDA5LCJzZXNzaW9uX3N0YXRlIjoiNWRmOTI4ZjQtMDhmMC00ZWI5LTliNjAtM2EwYWUyMmVmYzczIiwiYWNyIjoiMCIsImFsbG93ZWQtb3JpZ2lucyI6WyIqIl0sInJlYWxtX2FjY2VzcyI6eyJyb2xlcyI6WyJ1c2VyIl19LCJyZXNvdXJjZV9hY2Nlc3MiOnsibWFzdGVyLXJlYWxtIjp7InJvbGVzIjpbInZpZXctcmVhbG0iLCJ2aWV3LWlkZW50aXR5LXByb3ZpZGVycyIsIm1hbmFnZS1pZGVudGl0eS1wcm92aWRlcnMiLCJpbXBlcnNvbmF0aW9uIiwiY3JlYXRlLWNsaWVudCIsIm1hbmFnZS11c2VycyIsInF1ZXJ5LXJlYWxtcyIsInZpZXctYXV0aG9yaXphdGlvbiIsInF1ZXJ5LWNsaWVudHMiLCJxdWVyeS11c2VycyIsIm1hbmFnZS1ldmVudHMiLCJtYW5hZ2UtcmVhbG0iLCJ2aWV3LWV2ZW50cyIsInZpZXctdXNlcnMiLCJ2aWV3LWNsaWVudHMiLCJtYW5hZ2UtYXV0aG9yaXphdGlvbiIsIm1hbmFnZS1jbGllbnRzIiwicXVlcnktZ3JvdXBzIl19LCJhY2NvdW50Ijp7InJvbGVzIjpbIm1hbmFnZS1hY2NvdW50IiwibWFuYWdlLWFjY291bnQtbGlua3MiLCJ2aWV3LXByb2ZpbGUiXX19LCJyb2xlcyI6WyJ1c2VyIl19.ykpuOmlpzj75ecSI6cHbCATIeY4qpyut2hMc1a67Ycg`

// SNRGY-4345: the HTTP client used to drop ListOptions.Ids, so a list restricted to ids returned every id
func TestListsHonourIdsOverHttp(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctrl, err := NewTestClient(ctx)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(EmbedPermissionsClientIntoRouter(ctrl, http.NewServeMux(), "/permissions/", nil))
	defer server.Close()
	c := New(server.URL + "/permissions")

	for _, topic := range []string{"t1", "t2"} {
		if _, err, _ = c.SetTopic(InternalAdminToken, Topic{Id: topic}); err != nil {
			t.Fatal(err)
		}
	}
	owner := ResourcePermissions{UserPermissions: map[string]PermissionsMap{"testOwner": {Read: true, Write: true, Execute: true, Administrate: true}}}
	for _, id := range []string{"r1", "r2", "r3"} {
		if _, err, _ = c.SetPermission(InternalAdminToken, "t1", id, owner); err != nil {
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
		{"empty matches nothing", []string{}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			options := ListOptions{Ids: tc.ids}
			check := func(method string, ids []string, err error) {
				t.Helper()
				if err != nil {
					t.Fatalf("%v: %v", method, err)
				}
				slices.Sort(ids)
				if len(ids) == 0 && len(tc.expected) == 0 {
					return
				}
				if !reflect.DeepEqual(ids, tc.expected) {
					t.Errorf("%v: %v, expected %v", method, ids, tc.expected)
				}
			}

			ids, err, _ := c.ListAccessibleResourceIds(testUserToken, "t1", options, Read)
			check("ListAccessibleResourceIds as user", ids, err)

			ids, err, _ = c.ListAccessibleResourceIds(InternalAdminToken, "t1", options, Read)
			check("ListAccessibleResourceIds as admin", ids, err)

			ids, err, _ = c.AdminListResourceIds(InternalAdminToken, "t1", options)
			check("AdminListResourceIds", ids, err)

			resources, err, _ := c.ListResourcesWithAdminPermission(testUserToken, "t1", options)
			ids = nil
			for _, r := range resources {
				ids = append(ids, r.Id)
			}
			check("ListResourcesWithAdminPermission", ids, err)
		})
	}

	topics, err, _ := c.ListTopics(InternalAdminToken, ListOptions{Ids: []string{"t2"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(topics) != 1 || topics[0].Id != "t2" {
		t.Errorf("ListTopics restricted to t2: %v", topics)
	}
}
