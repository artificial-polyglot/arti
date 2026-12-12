package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// SetValue writes value at the mapping path keys (such as docker, latest) in the YAML file at
// path, changing only that value, so the file's comments and layout are kept.  The key must be on
// a line of its own with a plain scalar value.
func SetValue(path, value string, keys ...string) error {
	if len(keys) == 0 {
		return errors.New("SetValue needs a key")
	}
	dotted := strings.Join(keys, ".")
	line := regexp.MustCompile(`^(\s*` + regexp.QuoteMeta(keys[len(keys)-1]) + `:\s*)("[^"]*"|'[^']*'|[^\s#]+)`)
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	node := find(&root, keys...)
	if node == nil || node.Kind != yaml.ScalarNode {
		return fmt.Errorf("%s has no %s to set", path, dotted)
	}
	lines := bytes.Split(data, []byte("\n"))
	i := node.Line - 1
	if i < 0 || i >= len(lines) || !line.Match(lines[i]) {
		return fmt.Errorf("%s in %s is not on a line of its own (%s: VALUE)", dotted, path, keys[len(keys)-1])
	}
	lines[i] = line.ReplaceAll(lines[i], []byte("${1}"+value))
	return os.WriteFile(path, bytes.Join(lines, []byte("\n")), 0o644)
}

// find returns the value node at the mapping path keys, or nil.
func find(node *yaml.Node, keys ...string) *yaml.Node {
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		node = node.Content[0]
	}
	for _, key := range keys {
		if node.Kind != yaml.MappingNode {
			return nil
		}
		var next *yaml.Node
		for j := 0; j+1 < len(node.Content); j += 2 {
			if strings.TrimSpace(node.Content[j].Value) == key {
				next = node.Content[j+1]
				break
			}
		}
		if next == nil {
			return nil
		}
		node = next
	}
	return node
}
