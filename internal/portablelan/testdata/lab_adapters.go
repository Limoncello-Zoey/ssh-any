// Used only by the isolated controller build's overlay.
package portablelan

import "sshany/internal/link"

func adapters(links []link.Interface) (map[string]adapter, error) {
	out := make(map[string]adapter)
	for _, i := range links {
		if i.Name == "lanctrl" {
			out[i.Name] = adapter{Wired, i.Index, i.Index}
		}
	}
	return out, nil
}
