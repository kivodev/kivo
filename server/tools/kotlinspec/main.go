// Command kotlinspec trims the server's OpenAPI spec for the native apps'
// Kotlin client: it leaves out admin and non-client operations, prunes
// unreferenced components, and strips top-level schema enum lists so named
// enums stay open strings on older apps.
//
//	go run ./tools/kotlinspec -spec internal/api/openapi.yaml -out bin/openapi-kotlin.yaml
package main

import (
	"bytes"
	"flag"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

var httpMethods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

// dropAccess are access levels the native apps never call through the generated client.
var dropAccess = []string{"admin", "play"}

// dropTags are tags whose endpoints are web-only, WebSocket, or binary media fetched by URL.
var dropTags = []string{"api-keys", "events", "health", "history", "images", "media", "tasks"}

// dropOps are web-only onboarding or receiver-only operations inside kept tags.
var dropOps = []string{"getSetup", "completeSetup", "getInviteLink", "acceptInviteLink", "deleteCurrentCastToken", "getBandwidthTest"}

// extraSchemas are component schemas decoded outside generated API calls (WebSocket, preview JSON, Cast, errors).
var extraSchemas = []string{
	"DialogueBoost", "EventMessage", "KeepAliveMessage", "PreviewManifest", "Problem", "ResyncMessage", "SnapshotMessage",
}

func main() {
	spec := flag.String("spec", "internal/api/openapi.yaml", "the OpenAPI spec to read")
	out := flag.String("out", "bin/openapi-kotlin.yaml", "the trimmed spec to write")
	flag.Parse()
	b, err := os.ReadFile(*spec)
	if err != nil {
		log.Fatal(err)
	}
	trimmed, err := trim(b)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, trimmed, 0o644); err != nil {
		log.Fatal(err)
	}
}

func trim(b []byte) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("read spec: %w", err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("spec root must be a YAML mapping")
	}
	root := doc.Content[0]

	paths := mapValue(root, "paths")
	if paths != nil {
		filterPaths(paths)
	}

	components := mapValue(root, "components")
	if components != nil {
		pruneComponents(paths, components)
		if schemas := mapValue(components, "schemas"); schemas != nil {
			stripTopLevelEnums(schemas)
		}
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, fmt.Errorf("write spec: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func filterPaths(paths *yaml.Node) {
	kept := make([]*yaml.Node, 0, len(paths.Content))
	for i := 0; i+1 < len(paths.Content); i += 2 {
		key, item := paths.Content[i], paths.Content[i+1]
		if item.Kind != yaml.MappingNode {
			continue
		}
		itemKept := make([]*yaml.Node, 0, len(item.Content))
		hasOp := false
		for j := 0; j+1 < len(item.Content); j += 2 {
			mk, mv := item.Content[j], item.Content[j+1]
			if !slices.Contains(httpMethods, mk.Value) {
				itemKept = append(itemKept, mk, mv)
				continue
			}
			if keepOperation(mv) {
				itemKept = append(itemKept, mk, mv)
				hasOp = true
			}
		}
		if hasOp {
			item.Content = itemKept
			kept = append(kept, key, item)
		}
	}
	paths.Content = kept
}

func keepOperation(op *yaml.Node) bool {
	if op.Kind != yaml.MappingNode {
		return false
	}
	if access := mapValue(op, "x-kivo-access"); access != nil && slices.Contains(dropAccess, access.Value) {
		return false
	}
	if id := mapValue(op, "operationId"); id != nil && slices.Contains(dropOps, id.Value) {
		return false
	}
	if tags := mapValue(op, "tags"); tags != nil && tags.Kind == yaml.SequenceNode {
		for _, t := range tags.Content {
			if slices.Contains(dropTags, t.Value) {
				return false
			}
		}
	}
	return true
}

var componentSections = []string{"schemas", "responses", "parameters", "requestBodies"}

func pruneComponents(paths, components *yaml.Node) {
	defs := indexComponents(components)
	seen := reachableRefs(paths, defs)
	for _, sec := range componentSections {
		filterSection(mapValue(components, sec), "#/components/"+sec+"/", seen)
	}
}

func indexComponents(components *yaml.Node) map[string]*yaml.Node {
	defs := map[string]*yaml.Node{}
	for _, sec := range componentSections {
		m := mapValue(components, sec)
		if m == nil || m.Kind != yaml.MappingNode {
			continue
		}
		for i := 0; i+1 < len(m.Content); i += 2 {
			defs["#/components/"+sec+"/"+m.Content[i].Value] = m.Content[i+1]
		}
	}
	return defs
}

func reachableRefs(paths *yaml.Node, defs map[string]*yaml.Node) map[string]bool {
	seen := map[string]bool{}
	var queue []string
	enqueue := func(ref string) {
		if !seen[ref] {
			seen[ref] = true
			queue = append(queue, ref)
		}
	}
	if paths != nil {
		for _, ref := range collectRefs(paths) {
			enqueue(ref)
		}
	}
	for _, name := range extraSchemas {
		enqueue("#/components/schemas/" + name)
	}
	for len(queue) > 0 {
		ref := queue[0]
		queue = queue[1:]
		if node, ok := defs[ref]; ok {
			for _, next := range collectRefs(node) {
				enqueue(next)
			}
		}
	}
	return seen
}

func filterSection(m *yaml.Node, prefix string, seen map[string]bool) {
	if m == nil || m.Kind != yaml.MappingNode {
		return
	}
	kept := make([]*yaml.Node, 0, len(m.Content))
	for i := 0; i+1 < len(m.Content); i += 2 {
		if seen[prefix+m.Content[i].Value] {
			kept = append(kept, m.Content[i], m.Content[i+1])
		}
	}
	m.Content = kept
}

func collectRefs(n *yaml.Node) []string {
	var out []string
	var walk func(*yaml.Node)
	walk = func(node *yaml.Node) {
		switch node.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(node.Content); i += 2 {
				if node.Content[i].Value == "$ref" && node.Content[i+1].Kind == yaml.ScalarNode {
					if strings.HasPrefix(node.Content[i+1].Value, "#/components/") {
						out = append(out, node.Content[i+1].Value)
					}
				} else {
					walk(node.Content[i+1])
				}
			}
		case yaml.SequenceNode, yaml.DocumentNode:
			for _, c := range node.Content {
				walk(c)
			}
		}
	}
	walk(n)
	return out
}

// stripTopLevelEnums removes each named schema's top-level enum list so
// openapi-generator emits open strings instead of closed Kotlin enums.
func stripTopLevelEnums(schemas *yaml.Node) {
	if schemas.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(schemas.Content); i += 2 {
		schema := schemas.Content[i+1]
		if schema.Kind != yaml.MappingNode {
			continue
		}
		kept := make([]*yaml.Node, 0, len(schema.Content))
		for j := 0; j+1 < len(schema.Content); j += 2 {
			if schema.Content[j].Value == "enum" {
				continue
			}
			kept = append(kept, schema.Content[j], schema.Content[j+1])
		}
		schema.Content = kept
	}
}

func mapValue(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}
