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

package model

import (
	"context"
	"regexp"
)

const RequestIdHeader = "X-Request-Id"

type requestIdKey struct{}

var validRequestId = regexp.MustCompile(`^[A-Za-z0-9._:\-]{1,128}$`)

// ContextWithRequestId attaches a request id to ctx. The client sends it as X-Request-Id header,
// the api passes a received header on to the controller this way.
// Values which are not 1-128 characters of [A-Za-z0-9._:-] are ignored, because the id ends up in audit entries.
func ContextWithRequestId(ctx context.Context, id string) context.Context {
	if !validRequestId.MatchString(id) {
		return ctx
	}
	return context.WithValue(ctx, requestIdKey{}, id)
}

// RequestIdFromContext returns the request id set by ContextWithRequestId or "".
func RequestIdFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(requestIdKey{}).(string)
	return id
}
