package workspace

import (
	"bytes"
	"fmt"

	"gopkg.in/yaml.v3"

	"veritmo/internal/project/config"
)

// withClient is a project file with `client: <name>` as its client: it replaces the line the file has (the one a package carries) and
// otherwise puts one at the top, as the creation of a project does. The name is checked here with the rule of every other route.
func withClient(src []byte, client string) ([]byte, error) {
	if !config.ValidClient(client) {
		return nil, fmt.Errorf("client %q is not a client name: use %s, one to 32 lowercase letters, digits or hyphens", client, config.ClientPatternText)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, err
	}
	if doc.Kind == yaml.DocumentNode && len(doc.Content) == 1 && doc.Content[0].Kind == yaml.MappingNode {
		m := doc.Content[0]
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value != "client" {
				continue
			}
			m.Content[i+1].Kind, m.Content[i+1].Tag, m.Content[i+1].Value = yaml.ScalarNode, "!!str", client
			var buf bytes.Buffer
			enc := yaml.NewEncoder(&buf)
			enc.SetIndent(2)
			if err := enc.Encode(&doc); err != nil {
				return nil, err
			}
			return buf.Bytes(), nil
		}
	}
	return append([]byte("client: "+client+"\n"), src...), nil
}
