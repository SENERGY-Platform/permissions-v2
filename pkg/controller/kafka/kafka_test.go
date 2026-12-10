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

package kafka

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/SENERGY-Platform/permissions-v2/pkg/configuration"
	"github.com/SENERGY-Platform/permissions-v2/pkg/model"
	"github.com/segmentio/kafka-go"
)

func TestCommandJsonOmitsAuditFieldsWhenUnset(t *testing.T) {
	temp, err := json.Marshal(Command{Command: "RIGHTS", Id: "a", Rights: permissionsToRights(model.ResourcePermissions{})})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(temp), "audit") || strings.Contains(string(temp), "previous") {
		t.Error(string(temp))
	}
}

func TestCommandJsonKeepsExistingFields(t *testing.T) {
	cmd := Command{}
	err := json.Unmarshal([]byte(`{"command":"RIGHTS","id":"a","rights":{"user_rights":{"u":{"read":true}}},"audit":{"actor":{"id":"x","type":"user"},"request_id":"r"},"previous":{"user_rights":{}}}`), &cmd)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Id != "a" || !cmd.Rights.UserRights["u"].Read || cmd.Audit == nil || cmd.Audit.RequestId != "r" || cmd.Previous == nil {
		t.Errorf("%#v", cmd)
	}
}

func TestWriterRequiresAllAcks(t *testing.T) {
	writer := NewKafkaWriter(configuration.Config{KafkaUrl: "localhost:9092"}, model.Topic{PublishToKafkaTopic: "t"})
	if writer.RequiredAcks != kafka.RequireAll {
		t.Error(writer.RequiredAcks)
	}
}
