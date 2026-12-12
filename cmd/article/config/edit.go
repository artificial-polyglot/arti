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

var imageLine = regexp.MustCompile(`^(\s*image:\s*)("[^"]*"|'[^']*'|[^\s#]+)`)

// SetImage writes tag as docker.image in the operator file at path, changing only that value, so
// the file's comments and layout are kept.
func SetImage(path, tag string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	node := find(&root, "docker", "image")
	if node == nil {
		return fmt.Errorf("%s has no docker.image to set", path)
	}
	lines := bytes.Split(data, []byte("\n"))
	i := node.Line - 1
	if i < 0 || i >= len(lines) || !imageLine.Match(lines[i]) {
		return errors.New("docker.image in " + path + " is not on a line of its own (image: TAG)")
	}
	lines[i] = imageLine.ReplaceAll(lines[i], []byte("${1}"+tag))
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
