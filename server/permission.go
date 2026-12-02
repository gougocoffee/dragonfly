package server

import (
	"github.com/df-mc/dragonfly/server/permission"
	"github.com/df-mc/dragonfly/server/player"
	"github.com/df-mc/dragonfly/server/world"
)

// Permissions returns the player permission store of the server. The store is
// backed by permissions.json in the server's working directory.
func (srv *Server) Permissions() *permission.Store {
	return srv.permissions
}

// SetPermission assigns a permission role to the player with the name passed
// and persists it. If the player is currently online, the role is applied
// immediately.
func (srv *Server) SetPermission(name string, role permission.Role) error {
	if err := srv.permissions.Set(name, role); err != nil {
		return err
	}
	if handle, ok := srv.PlayerByName(name); ok {
		player.Do(handle, func(_ *world.Tx, p *player.Player) {
			p.SetPermission(role)
		})
	}
	return nil
}
