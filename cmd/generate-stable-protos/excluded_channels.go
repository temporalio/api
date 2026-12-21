package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/bufbuild/protocompile/experimental/ir"
	"github.com/bufbuild/protocompile/experimental/seq"
)

// excludedChannel describes a proto package prefix or message root whose wire
// representation bypasses gRPC unary payload draft omission. No draft field or
// draft message may be declared on, or transitively reachable from, a matching
// message.
type excludedChannel struct {
	// packagePrefix, when non-empty, matches every message whose full name
	// starts with this prefix (must end with ".").
	packagePrefix string
	// message, when non-empty, matches the message with this exact full name
	// as well as any message lexically nested inside it.
	message string
	// reason explains why the channel is excluded and is included in validation
	// errors.
	reason string
}

func (c excludedChannel) matches(fullName ir.FullName) bool {
	name := string(fullName)
	if c.packagePrefix != "" {
		return strings.HasPrefix(name, c.packagePrefix)
	}
	return name == c.message || strings.HasPrefix(name, c.message+".")
}

// excludedChannels enumerates wire channels that do not pass through the gRPC
// unary DraftFieldsInterceptor (gRPC status error details and direct Nexus HTTP
// handlers). Keep this registry aligned with the corresponding checks in api-go
// and temporal.
var excludedChannels = []excludedChannel{
	// Excluded package prefixes.
	{
		packagePrefix: "temporal.api.errordetails.v1.",
		reason:        "travels through gRPC status details, which are excluded from unary payload draft omission",
	},
	{
		packagePrefix: "temporal.api.nexus.v1.",
		reason:        "Nexus protocol package whose messages cross direct Nexus HTTP handlers (bypassing the gRPC DraftFieldsInterceptor); banning the package prefix prevents new top-level nexus.v1 messages from silently leaking over HTTP",
	},

	// Excluded message roots.
	{
		message: "temporal.api.common.v1.Link",
		reason:  "converted directly to/from HTTP Link headers across inbound and outbound Nexus HTTP boundaries (start, cancel, completion, and outbound callbacks)",
	},
	{
		message: "temporal.api.common.v1.Payload",
		reason:  "serialized/deserialized directly via commonnexus.PayloadSerializer on Nexus HTTP boundaries (also transitively reachable from errordetails.v1)",
	},
	{
		message: "temporal.api.failure.v1.Failure",
		reason:  "serialized/deserialized directly via protojson inside Nexus HTTP failure details (also transitively reachable from errordetails.v1)",
	},
}

func excludedChannelFor(fullName ir.FullName) (excludedChannel, bool) {
	for _, ch := range excludedChannels {
		if ch.matches(fullName) {
			return ch, true
		}
	}
	return excludedChannel{}, false
}

// validateExcludedChannels rejects any excluded wire-channel message that is
// directly or transitively draft-affected across the IR corpus.
func validateExcludedChannels(tags draftTags, paths []string, byPath map[string]*ir.File) error {
	var messages []ir.Type
	for _, p := range paths {
		for t := range seq.Values(byPath[p].AllTypes()) {
			if t.IsMessage() && !t.IsMapEntry() {
				messages = append(messages, t)
			}
		}
	}
	sort.Slice(messages, func(i, j int) bool {
		return messages[i].FullName() < messages[j].FullName()
	})

	affected := computeDraftAffectedMessages(tags, messages)
	for _, t := range messages {
		if !affected[t.FullName()] {
			continue
		}
		if ch, ok := excludedChannelFor(t.FullName()); ok {
			return fmt.Errorf("%s: draft fields or messages cannot be reachable from excluded wire channel (%s)", t.FullName(), ch.reason)
		}
	}
	return nil
}

// computeDraftAffectedMessages computes the fixed point of messages affected by
// draft annotations using the same rules as the draft-omission classifier:
// direct draft fields, draft_message on the message or any enclosing lexical
// message, fields referencing draft types (singular, repeated, oneof, or map
// values, including nested enums/messages), and transitive references through
// non-draft messages (handling cycles cleanly).
func computeDraftAffectedMessages(tags draftTags, messages []ir.Type) map[ir.FullName]bool {
	affected := make(map[ir.FullName]bool)
	for changed := true; changed; {
		changed = false
		for _, t := range messages {
			name := t.FullName()
			if affected[name] {
				continue
			}
			if isDraftType(tags, t) {
				affected[name] = true
				changed = true
				continue
			}
			for m := range seq.Values(t.Members()) {
				if m.IsSynthetic() {
					continue
				}
				if isDraftMember(tags, m) {
					affected[name] = true
					changed = true
					break
				}
				if child := memberMessageType(m); !child.IsZero() && affected[child.FullName()] {
					affected[name] = true
					changed = true
					break
				}
			}
		}
	}
	return affected
}

func memberMessageType(m ir.Member) ir.Type {
	t := m.Element()
	if m.IsMap() {
		_, value := t.EntryFields()
		t = value.Element()
	}
	if !t.IsMessage() {
		return ir.Type{}
	}
	return t
}
