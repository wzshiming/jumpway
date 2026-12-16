//go:build !linux && !darwin

package sockowner

import "context"

// lookup picks the owners of sockets out of every owner, as the platform can only list them all.
func lookup(ctx context.Context, sockets []Socket) (map[Socket]Process, error) {
	owners, err := Owners(ctx)
	if err != nil {
		return nil, err
	}
	return pick(owners, sockets), nil
}
