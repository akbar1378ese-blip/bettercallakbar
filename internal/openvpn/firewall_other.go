//go:build !linux

package openvpn

func hostRouteExists(network, mask, ownDevice string) bool {
	return false
}

func applyRouting(inst Instance, comment string) error {
	return nil
}

func removeRouting(comment string, id int) {
}
