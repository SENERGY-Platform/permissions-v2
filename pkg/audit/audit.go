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

// Package audit holds the audit data which is stored with a resource until its permissions are published.
// It is kept apart from pkg/model so that the client library does not depend on the audit models.
package audit

import (
	"time"

	"github.com/SENERGY-Platform/models/go/models"
	"github.com/SENERGY-Platform/permissions-v2/pkg/model"
)

// Publish is the audit data of one permissions change.
// It is stored with the resource and published unchanged by the retry loop.
type Publish struct {
	Audit    *models.AuditInfo          `json:"audit,omitempty"`
	Previous *model.ResourcePermissions `json:"previous,omitempty"` // nil if the resource did not exist before
}

// Unsynced is a resource whose last change has not been published yet.
type Unsynced struct {
	model.Resource
	Publish
	// Timestamp is the time of the stored change, to be given to MarkResourceAsSynced after publishing.
	Timestamp time.Time
}
