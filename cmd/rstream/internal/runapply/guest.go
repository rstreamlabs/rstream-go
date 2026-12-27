// See LICENSE file in the project root for license information.

package runapply

import (
	"github.com/rstreamlabs/rstream-go"
	"gopkg.in/yaml.v3"
)

// Check presence before pointer decoding can collapse guest: null into an absent rule.
func validateGuestMappings(data []byte) error {
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return err
	}
	var visit func(*yaml.Node, string) error
	visit = func(node *yaml.Node, parent string) error {
		if node.Kind == yaml.MappingNode {
			for i := 0; i < len(node.Content); i += 2 {
				name, child := node.Content[i].Value, node.Content[i+1]
				if name == "guest" && parent != "labels" {
					if child.Kind != yaml.MappingNode || len(child.Content) == 0 {
						return rstream.ErrGuestPolicy
					}
					for j := 1; j < len(child.Content); j += 2 {
						if child.Content[j].Tag == "!!null" || child.Content[j].Kind == yaml.AliasNode {
							return rstream.ErrGuestPolicy
						}
					}
				}
				if err := visit(child, name); err != nil {
					return err
				}
			}
		} else {
			for _, child := range node.Content {
				if err := visit(child, parent); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visit(&document, "")
}
