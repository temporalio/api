package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExcludedChannelDraftValidation(t *testing.T) {
	draftSchema, err := os.ReadFile("testdata/classification/valid/input/temporal/api_next/protometa/v1/draft.proto")
	if err != nil {
		t.Fatal(err)
	}

	writeCorpus := func(t *testing.T, files map[string]string) string {
		t.Helper()
		root := t.TempDir()
		all := map[string]string{
			draftTagsPath: string(draftSchema),
		}
		for k, v := range files {
			all[k] = v
		}
		for rel, body := range all {
			path := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return root
	}

	tests := []struct {
		name      string
		files     map[string]string
		wantError []string // empty means must succeed
	}{
		{
			name: "direct draft field on nexus.v1 message rejected",
			files: map[string]string{
				"temporal/api_next/nexus/v1/message.proto": `syntax = "proto3";
package temporal.api.nexus.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message StartOperationRequest {
  string service = 1;
  string experimental = 2 [(temporal.api.protometa.v1.draft) = "nexus-exp"];
}
`,
			},
			wantError: []string{
				"temporal.api.nexus.v1.StartOperationRequest",
				"direct Nexus HTTP handlers",
			},
		},
		{
			name: "direct draft_message on errordetails.v1 message rejected",
			files: map[string]string{
				"temporal/api_next/errordetails/v1/message.proto": `syntax = "proto3";
package temporal.api.errordetails.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message ExperimentalFailure {
  option (temporal.api.protometa.v1.draft_message) = "err-exp";
  string detail = 1;
}
`,
			},
			wantError: []string{
				"temporal.api.errordetails.v1.ExperimentalFailure",
				"gRPC status details",
			},
		},
		{
			name: "direct draft field on common.v1.Link rejected",
			files: map[string]string{
				"temporal/api_next/common/v1/message.proto": `syntax = "proto3";
package temporal.api.common.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Link {
  string stable = 1;
  string extra = 2 [(temporal.api.protometa.v1.draft) = "link-exp"];
}
`,
			},
			wantError: []string{
				"temporal.api.common.v1.Link",
				"HTTP Link headers",
			},
		},
		{
			name: "direct draft field on nested message inside common.v1.Link rejected",
			files: map[string]string{
				"temporal/api_next/common/v1/message.proto": `syntax = "proto3";
package temporal.api.common.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Link {
  message WorkflowEvent {
    string workflow_id = 1;
    string extra = 2 [(temporal.api.protometa.v1.draft) = "link-exp"];
  }
  oneof variant {
    WorkflowEvent workflow_event = 1;
  }
}
`,
			},
			wantError: []string{
				"temporal.api.common.v1.Link",
				"HTTP Link headers",
			},
		},
		{
			name: "direct draft field on unreferenced nested message inside common.v1.Link rejected",
			files: map[string]string{
				"temporal/api_next/common/v1/message.proto": `syntax = "proto3";
package temporal.api.common.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Link {
  message UnusedNested {
    string extra = 1 [(temporal.api.protometa.v1.draft) = "link-exp"];
  }
  string stable = 1;
}
`,
			},
			wantError: []string{
				"temporal.api.common.v1.Link.UnusedNested",
				"HTTP Link headers",
			},
		},
		{
			name: "direct draft field on common.v1.Payload rejected",
			files: map[string]string{
				"temporal/api_next/common/v1/message.proto": `syntax = "proto3";
package temporal.api.common.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Payload {
  bytes data = 1;
  string extra = 2 [(temporal.api.protometa.v1.draft) = "payload-exp"];
}
`,
			},
			wantError: []string{
				"temporal.api.common.v1.Payload",
				"commonnexus.PayloadSerializer",
			},
		},
		{
			name: "direct draft field on failure.v1.Failure rejected",
			files: map[string]string{
				"temporal/api_next/failure/v1/message.proto": `syntax = "proto3";
package temporal.api.failure.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Failure {
  string message = 1;
  string extra = 2 [(temporal.api.protometa.v1.draft) = "failure-exp"];
}
`,
			},
			wantError: []string{
				"temporal.api.failure.v1.Failure",
				"protojson",
			},
		},
		{
			name: "transitive draft field via shared non-draft message from common.v1.Link rejected",
			files: map[string]string{
				"temporal/api_next/common/v1/shared.proto": `syntax = "proto3";
package temporal.api.common.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Execution {
  string business_id = 1;
  string experimental = 2 [(temporal.api.protometa.v1.draft) = "exec-exp"];
}
`,
				"temporal/api_next/common/v1/message.proto": `syntax = "proto3";
package temporal.api.common.v1;
import "temporal/api_next/common/v1/shared.proto";
message Link {
  message Callback {
    Execution execution = 1;
  }
  oneof variant {
    Callback callback = 1;
  }
}
`,
			},
			wantError: []string{
				"temporal.api.common.v1.Link",
				"HTTP Link headers",
			},
		},
		{
			name: "transitive draft field via map value from nexus.v1 message rejected",
			files: map[string]string{
				"temporal/api_next/common/v1/shared.proto": `syntax = "proto3";
package temporal.api.common.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Meta {
  string stable = 1;
  string experimental = 2 [(temporal.api.protometa.v1.draft) = "meta-exp"];
}
`,
				"temporal/api_next/nexus/v1/message.proto": `syntax = "proto3";
package temporal.api.nexus.v1;
import "temporal/api_next/common/v1/shared.proto";
message Request {
  map<string, temporal.api.common.v1.Meta> meta_by_key = 1;
}
`,
			},
			wantError: []string{
				"temporal.api.nexus.v1.Request",
				"direct Nexus HTTP handlers",
			},
		},
		{
			name: "transitive draft field via cycle from nexus.v1 message rejected",
			files: map[string]string{
				"temporal/api_next/common/v1/cycle.proto": `syntax = "proto3";
package temporal.api.common.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message CycleA {
  CycleB next = 1;
}
message CycleB {
  CycleA back = 1;
  string experimental = 2 [(temporal.api.protometa.v1.draft) = "cycle-exp"];
}
`,
				"temporal/api_next/nexus/v1/message.proto": `syntax = "proto3";
package temporal.api.nexus.v1;
import "temporal/api_next/common/v1/cycle.proto";
message Response {
  repeated temporal.api.common.v1.CycleA items = 1;
}
`,
			},
			wantError: []string{
				"temporal.api.nexus.v1.Response",
				"direct Nexus HTTP handlers",
			},
		},
		{
			name: "field referencing nested enum of draft_message from common.v1.Link rejected",
			files: map[string]string{
				"temporal/api_next/common/v1/draft_holder.proto": `syntax = "proto3";
package temporal.api.common.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message DraftHolder {
  option (temporal.api.protometa.v1.draft_message) = "holder-exp";
  enum Kind {
    KIND_UNSPECIFIED = 0;
  }
}
`,
				"temporal/api_next/common/v1/message.proto": `syntax = "proto3";
package temporal.api.common.v1;
import "temporal/api_next/common/v1/draft_holder.proto";
message Link {
  DraftHolder.Kind kind = 1;
}
`,
			},
			wantError: []string{
				"temporal.api.common.v1.Link",
				"HTTP Link headers",
			},
		},
		{
			name: "cycle without draft fields reachable from excluded message allowed",
			files: map[string]string{
				"temporal/api_next/common/v1/cycle.proto": `syntax = "proto3";
package temporal.api.common.v1;
message CycleA { CycleB next = 1; }
message CycleB { CycleA back = 1; string stable = 2; }
`,
				"temporal/api_next/nexus/v1/message.proto": `syntax = "proto3";
package temporal.api.nexus.v1;
import "temporal/api_next/common/v1/cycle.proto";
message Response {
  temporal.api.common.v1.CycleA root = 1;
}
`,
			},
		},
		{
			name: "non-excluded message referencing excluded messages with its own draft field allowed",
			files: map[string]string{
				"temporal/api_next/common/v1/message.proto": `syntax = "proto3";
package temporal.api.common.v1;
message Link {
  string url = 1;
}
`,
				"temporal/api_next/nexus/v1/message.proto": `syntax = "proto3";
package temporal.api.nexus.v1;
message PropagatedSerializationContext {
  string encoding = 1;
}
`,
				"temporal/api_next/workflow/v1/message.proto": `syntax = "proto3";
package temporal.api.workflow.v1;
import "temporal/api_next/protometa/v1/draft.proto";
import "temporal/api_next/common/v1/message.proto";
import "temporal/api_next/nexus/v1/message.proto";
message WorkflowExecutionInfo {
  temporal.api.common.v1.Link link = 1;
  temporal.api.nexus.v1.PropagatedSerializationContext nexus_ctx = 2;
  string own_draft = 3 [(temporal.api.protometa.v1.draft) = "wf-exp"];
}
`,
			},
		},
		{
			name: "non-excluded sibling package and message names with draft fields allowed",
			files: map[string]string{
				"temporal/api_next/common/v1/message.proto": `syntax = "proto3";
package temporal.api.common.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Payload {
  bytes data = 1;
}
message Payloads {
  repeated Payload payloads = 1;
  string extra = 2 [(temporal.api.protometa.v1.draft) = "payloads-exp"];
}
`,
				"temporal/api_next/nexusoperation/v1/message.proto": `syntax = "proto3";
package temporal.api.nexusoperation.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message OperationInfo {
  string experimental = 1 [(temporal.api.protometa.v1.draft) = "op-exp"];
}
`,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := writeCorpus(t, tc.files)
			err := stableProtosGenerator(t.Context(), root, t.TempDir())
			if len(tc.wantError) == 0 {
				if err != nil {
					t.Fatalf("expected success, got %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %v, got nil", tc.wantError)
			}
			for _, substr := range tc.wantError {
				if !strings.Contains(err.Error(), substr) {
					t.Fatalf("expected error containing %q, got %v", substr, err)
				}
			}
		})
	}
}
