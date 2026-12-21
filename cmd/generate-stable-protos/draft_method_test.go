package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeDraftMethodCorpus(t *testing.T, files map[string]string) string {
	t.Helper()
	draftSchema, err := os.ReadFile("testdata/classification/draft-method/input/temporal/api_next/protometa/v1/draft.proto")
	if err != nil {
		t.Fatal(err)
	}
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

func TestDraftMethodProjection(t *testing.T) {
	const googleAnnotations = `syntax = "proto3";
package google.api;
import "google/protobuf/descriptor.proto";
message HttpRule {
  string post = 4;
  string body = 7;
}
extend google.protobuf.MethodOptions {
  HttpRule http = 72295728;
}
`
	root := writeDraftMethodCorpus(t, map[string]string{
		"google/api/annotations.proto": googleAnnotations,
		"temporal/api_next/workflowservice/v1/draft_types.proto": `syntax = "proto3";

package temporal.api.workflowservice.v1;

import "temporal/api_next/protometa/v1/draft.proto";

// DRAFT request comment.
message DraftRequest {
  option (temporal.api.protometa.v1.draft_message) = "feature-a";
  string id = 1;
}

// DRAFT response comment.
message DraftResponse {
  option (temporal.api.protometa.v1.draft_message) = "feature-a";
  string result = 1;
}
`,
		"temporal/api_next/workflowservice/v1/stable_types.proto": `syntax = "proto3";

package temporal.api.workflowservice.v1;

message StableRequest {
  string id = 1;
}

message StableResponse {
  string result = 1;
}
`,
		"temporal/api_next/workflowservice/v1/service.proto": `syntax = "proto3";

package temporal.api.workflowservice.v1;

import "google/api/annotations.proto";
import "temporal/api_next/protometa/v1/draft.proto";
import "temporal/api_next/workflowservice/v1/draft_types.proto";
import "temporal/api_next/workflowservice/v1/stable_types.proto";

// WorkflowService comment.
service WorkflowService {
  // DRAFT leading comment on DraftRPC.
  rpc DraftRPC(DraftRequest) returns (DraftResponse) {
    // DRAFT comment inside option block.
    option (google.api.http) = {
      post: "/api/v1/draft"
      body: "*"
    };
    option (temporal.api.protometa.v1.draft_method) = "feature-a";
  } // DRAFT same-line trailing comment.

  // DRAFT leading comment on DraftStableIORPC.
  rpc DraftStableIORPC(StableRequest) returns (StableResponse) {
    option (temporal.api.protometa.v1.draft_method) = "feature-b";
  }

  // StableRPC comment.
  rpc StableRPC(StableRequest) returns (StableResponse);
}
`,
		"temporal/api_next/operatorservice/v1/service.proto": `syntax = "proto3";

package temporal.api.operatorservice.v1;

import "temporal/api_next/protometa/v1/draft.proto";

message OpRequest {}
message OpResponse {}

service OperatorService {
  // DRAFT operator RPC.
  rpc DraftOp(OpRequest) returns (OpResponse) {
    option (temporal.api.protometa.v1.draft_method) = "op-feature";
  }

  // Stable operator RPC.
  rpc StableOp(OpRequest) returns (OpResponse);
}
`,
	})

	out := t.TempDir()
	if err := stableProtosGenerator(t.Context(), root, out); err != nil {
		t.Fatal(err)
	}
	actual := readTree(t, out)

	serviceProto := actual["temporal/api/workflowservice/v1/service.proto"]
	for _, forbidden := range []string{
		"DraftRPC",
		"DraftStableIORPC",
		"google/api/annotations.proto",
		"google.api.http",
		"draft_types.proto",
		"draft.proto",
		"DRAFT",
		"feature-a",
		"feature-b",
	} {
		if strings.Contains(serviceProto, forbidden) {
			t.Fatalf("stable service.proto should not contain %q:\n%s", forbidden, serviceProto)
		}
	}
	for _, required := range []string{
		`import "temporal/api/workflowservice/v1/stable_types.proto";`,
		"// WorkflowService comment.",
		"// StableRPC comment.",
		"rpc StableRPC(StableRequest) returns (StableResponse);",
	} {
		if !strings.Contains(serviceProto, required) {
			t.Fatalf("stable service.proto missing %q:\n%s", required, serviceProto)
		}
	}

	draftTypesProto := actual["temporal/api/workflowservice/v1/draft_types.proto"]
	for _, forbidden := range []string{"DraftRequest", "DraftResponse", "DRAFT", "draft.proto"} {
		if strings.Contains(draftTypesProto, forbidden) {
			t.Fatalf("stable draft_types.proto should not contain %q:\n%s", forbidden, draftTypesProto)
		}
	}

	opServiceProto := actual["temporal/api/operatorservice/v1/service.proto"]
	if strings.Contains(opServiceProto, "DraftOp") || strings.Contains(opServiceProto, "DRAFT") {
		t.Fatalf("stable operatorservice service.proto leaked draft RPC:\n%s", opServiceProto)
	}
	if !strings.Contains(opServiceProto, "rpc StableOp(OpRequest) returns (OpResponse);") {
		t.Fatalf("stable operatorservice service.proto missing StableOp:\n%s", opServiceProto)
	}
}

func TestDraftMethodCommentLeaks(t *testing.T) {
	tests := []struct {
		name  string
		proto string
		want  string
	}{
		{
			name: "detached section header before draft_method",
			proto: `syntax = "proto3";
package temporal.api.workflowservice.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Req {}
message Resp {}
service WorkflowService {
  rpc StableRPC(Req) returns (Resp);

  // Section header for draft RPCs.

  // Leading doc of DraftRPC.
  rpc DraftRPC(Req) returns (Resp) {
    option (temporal.api.protometa.v1.draft_method) = "feature-a";
  }
}
`,
			want: `comment "Section header for draft RPCs." of a removed draft declaration survives`,
		},
		{
			name: "detached comment after draft_method before next stable RPC",
			proto: `syntax = "proto3";
package temporal.api.workflowservice.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Req {}
message Resp {}
service WorkflowService {
  rpc DraftRPC(Req) returns (Resp) {
    option (temporal.api.protometa.v1.draft_method) = "feature-a";
  }

  // Detached comment after DraftRPC.

  // Leading doc of StableRPC.
  rpc StableRPC(Req) returns (Resp);
}
`,
			want: `comment "// Detached comment after DraftRPC." after a removed draft declaration would survive`,
		},
		{
			name: "next-line trailing comment after draft_method",
			proto: `syntax = "proto3";
package temporal.api.workflowservice.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Req {}
message Resp {}
service WorkflowService {
  rpc DraftRPC(Req) returns (Resp) {
    option (temporal.api.protometa.v1.draft_method) = "feature-a";
  }
  // Next-line trailing comment of DraftRPC.

  rpc StableRPC(Req) returns (Resp);
}
`,
			want: `comment "// Next-line trailing comment of DraftRPC." after a removed draft declaration would survive`,
		},
		{
			name: "dangling comment after last draft_method before closing brace",
			proto: `syntax = "proto3";
package temporal.api.workflowservice.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Req {}
message Resp {}
service WorkflowService {
  rpc StableRPC(Req) returns (Resp);
  rpc DraftRPC(Req) returns (Resp) {
    option (temporal.api.protometa.v1.draft_method) = "feature-a";
  }

  // Dangling note about DraftRPC.
}
`,
			want: `comment "// Dangling note about DraftRPC." after a removed draft declaration would survive`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := writeDraftMethodCorpus(t, map[string]string{
				"temporal/api_next/workflowservice/v1/service.proto": tc.proto,
			})
			out := t.TempDir()
			err := stableProtosGenerator(t.Context(), root, out)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				if err == nil {
					data, _ := os.ReadFile(filepath.Join(out, "temporal/api/workflowservice/v1/service.proto"))
					t.Fatalf("want error containing %q, got <nil>; output:\n%s", tc.want, data)
				}
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestDraftMethodValidation(t *testing.T) {
	tests := []struct {
		name      string
		proto     string
		wantError string // empty means must succeed
	}{
		{
			name: "empty feature rejected",
			proto: `syntax = "proto3";
package temporal.api.workflowservice.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Req {}
message Resp {}
service WorkflowService {
  rpc DraftRPC(Req) returns (Resp) {
    option (temporal.api.protometa.v1.draft_method) = "";
  }
}
`,
			wantError: "nonempty",
		},
		{
			name: "whitespace-only feature rejected",
			proto: `syntax = "proto3";
package temporal.api.workflowservice.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Req {}
message Resp {}
service WorkflowService {
  rpc DraftRPC(Req) returns (Resp) {
    option (temporal.api.protometa.v1.draft_method) = "   ";
  }
}
`,
			wantError: "whitespace",
		},
		{
			name: "internal whitespace feature rejected",
			proto: `syntax = "proto3";
package temporal.api.workflowservice.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Req {}
message Resp {}
service WorkflowService {
  rpc DraftRPC(Req) returns (Resp) {
    option (temporal.api.protometa.v1.draft_method) = "feature a";
  }
}
`,
			wantError: "whitespace",
		},
		{
			name: "trailing whitespace feature rejected",
			proto: `syntax = "proto3";
package temporal.api.workflowservice.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Req {}
message Resp {}
service WorkflowService {
  rpc DraftRPC(Req) returns (Resp) {
    option (temporal.api.protometa.v1.draft_method) = "feature-a ";
  }
}
`,
			wantError: "whitespace",
		},
		{
			name: "server streaming rejected",
			proto: `syntax = "proto3";
package temporal.api.workflowservice.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Req {}
message Resp {}
service WorkflowService {
  rpc StreamRPC(Req) returns (stream Resp) {
    option (temporal.api.protometa.v1.draft_method) = "feature-a";
  }
}
`,
			wantError: "draft_method is not supported on streaming RPC",
		},
		{
			name: "bidirectional streaming rejected",
			proto: `syntax = "proto3";
package temporal.api.workflowservice.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Req {}
message Resp {}
service WorkflowService {
  rpc StreamRPC(stream Req) returns (stream Resp) {
    option (temporal.api.protometa.v1.draft_method) = "feature-a";
  }
}
`,
			wantError: "draft_method is not supported on streaming RPC",
		},
		{
			name: "uncovered service in workflowservice package rejected",
			proto: `syntax = "proto3";
package temporal.api.workflowservice.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Req {}
message Resp {}
service OtherService {
  rpc DraftRPC(Req) returns (Resp) {
    option (temporal.api.protometa.v1.draft_method) = "feature-a";
  }
}
`,
			wantError: "draft_method is not supported on service",
		},
		{
			name: "synthetic non-temporal.api package allowed",
			proto: `syntax = "proto3";
package fixture;
import "temporal/api_next/protometa/v1/draft.proto";
message Req {}
message Resp {}
service SyntheticService {
  rpc DraftRPC(Req) returns (Resp) {
    option (temporal.api.protometa.v1.draft_method) = "feature-a";
  }
}
`,
		},
		{
			name: "mismatched output draft_message rejected",
			proto: `syntax = "proto3";
package temporal.api.workflowservice.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Req {}
message DraftResp {
  option (temporal.api.protometa.v1.draft_message) = "feature-b";
}
service WorkflowService {
  rpc DraftRPC(Req) returns (DraftResp) {
    option (temporal.api.protometa.v1.draft_method) = "feature-a";
  }
}
`,
			wantError: "does not match",
		},
		{
			name: "mismatched enclosing parent draft_message rejected",
			proto: `syntax = "proto3";
package temporal.api.workflowservice.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Outer {
  option (temporal.api.protometa.v1.draft_message) = "feature-b";
  message Inner {
    option (temporal.api.protometa.v1.draft_message) = "feature-a";
  }
}
message Resp {}
service WorkflowService {
  rpc DraftRPC(Outer.Inner) returns (Resp) {
    option (temporal.api.protometa.v1.draft_method) = "feature-a";
  }
}
`,
			wantError: "does not match",
		},
		{
			name: "mismatched enclosing parent with unannotated nested message rejected",
			proto: `syntax = "proto3";
package temporal.api.workflowservice.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Outer {
  option (temporal.api.protometa.v1.draft_message) = "feature-b";
  message Inner {}
}
message Resp {}
service WorkflowService {
  rpc DraftRPC(Outer.Inner) returns (Resp) {
    option (temporal.api.protometa.v1.draft_method) = "feature-a";
  }
}
`,
			wantError: "does not match",
		},
		{
			name: "matching enclosing parent with unannotated nested message allowed",
			proto: `syntax = "proto3";
package temporal.api.workflowservice.v1;
import "temporal/api_next/protometa/v1/draft.proto";
message Outer {
  option (temporal.api.protometa.v1.draft_message) = "feature-a";
  message Inner {}
}
message Resp {}
service WorkflowService {
  rpc DraftRPC(Outer.Inner) returns (Resp) {
    option (temporal.api.protometa.v1.draft_method) = "feature-a";
  }
}
`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := writeDraftMethodCorpus(t, map[string]string{
				"temporal/api_next/fixture.proto": tc.proto,
			})
			err := stableProtosGenerator(t.Context(), root, t.TempDir())
			if tc.wantError == "" {
				if err != nil {
					t.Fatalf("expected success, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("want error containing %q, got %v", tc.wantError, err)
			}
		})
	}
}
