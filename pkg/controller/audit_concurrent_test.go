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
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/SENERGY-Platform/models/go/models"
	"github.com/SENERGY-Platform/permissions-v2/pkg/model"
)

// Parallel writes to one resource must not fail, each caller must get a different, actually stored state as previous,
// and only one of several parallel creators may see the resource as new.
func TestSetResourceWithAuditConcurrent(t *testing.T) {
	const n = 40
	for _, synced := range []bool{false, true} {
		t.Run(fmt.Sprint("synced=", synced), func(t *testing.T) {
			ctrl, _ := setupAuditTest(t)

			run := func(resourceId string) (previous []*model.ResourcePermissions) {
				previous = make([]*model.ResourcePermissions, n)
				errs := make([]error, n)
				wg := sync.WaitGroup{}
				for i := 0; i < n; i++ {
					wg.Add(1)
					go func(i int) {
						defer wg.Done()
						previous[i], errs[i] = ctrl.db.SetResourceWithAudit(nil, model.Resource{
							Id: resourceId, TopicId: "a", ResourcePermissions: userPerms(fmt.Sprint("w", i)),
						}, time.Now(), synced, models.SystemAuditInfo(fmt.Sprint("req", i)))
					}(i)
				}
				wg.Wait()
				for i, err := range errs {
					if err != nil {
						t.Errorf("writer %v: %v", i, err)
					}
				}
				return previous
			}

			t.Run("update existing", func(t *testing.T) {
				err := ctrl.db.SetResource(nil, model.Resource{Id: "existing", TopicId: "a", ResourcePermissions: userPerms("seed")}, time.Now(), true)
				if err != nil {
					t.Fatal(err)
				}
				previous := run("existing")
				stored := map[string]bool{"seed": true}
				for i := 0; i < n; i++ {
					stored[fmt.Sprint("w", i)] = true
				}
				seen := map[string]int{}
				for _, p := range previous {
					if p == nil {
						t.Error("previous must exist")
						continue
					}
					if len(p.UserPermissions) != 1 {
						t.Errorf("unexpected previous %#v", p)
						continue
					}
					for user := range p.UserPermissions {
						if !stored[user] {
							t.Errorf("previous %v was never stored", user)
						}
						seen[user]++
					}
				}
				for user, count := range seen {
					if count > 1 {
						t.Errorf("previous %v returned %v times", user, count)
					}
				}
				if seen["seed"] != 1 {
					t.Errorf("seed must be the previous of exactly one writer, got %v", seen["seed"])
				}
			})

			t.Run("create new", func(t *testing.T) {
				previous := run("new")
				nils := 0
				for _, p := range previous {
					if p == nil {
						nils++
					}
				}
				if nils != 1 {
					t.Errorf("exactly one writer must create the resource, got %v", nils)
				}
			})
		})
	}
}

// A publish of an older change must not mark a newer, unpublished change as synced.
func TestMarkOfOlderPublishKeepsNewerChange(t *testing.T) {
	ctrl, _ := setupAuditTest(t)
	older := time.Now().Add(-time.Hour)
	newer := older.Add(time.Minute)
	r := model.Resource{Id: "r", TopicId: "a", ResourcePermissions: userPerms("u1")}
	if _, err := ctrl.db.SetResourceWithAudit(nil, r, older, false, models.SystemAuditInfo("old")); err != nil {
		t.Fatal(err)
	}
	r.ResourcePermissions = userPerms("u2")
	if _, err := ctrl.db.SetResourceWithAudit(nil, r, newer, false, models.SystemAuditInfo("new")); err != nil {
		t.Fatal(err)
	}
	if err := ctrl.db.MarkResourceAsSynced(nil, "a", "r", older); err != nil {
		t.Fatal(err)
	}
	list, err := ctrl.db.ListUnsyncedResourcesWithAudit(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Audit == nil || list[0].Audit.RequestId != "new" || list[0].Previous == nil ||
		!reflect.DeepEqual(list[0].Previous.UserPermissions, userPerms("u1").UserPermissions) {
		t.Errorf("newer change lost its state: %#v", list)
	}
}
