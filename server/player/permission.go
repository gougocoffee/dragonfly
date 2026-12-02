package player

import "github.com/df-mc/dragonfly/server/permission"

// Permission returns the visitor/member/operator/custom role of the player.
func (p *Player) Permission() permission.Role {
	return p.perm
}

// SetPermission changes the permission role of the player and immediately
// sends the new abilities to its client.
func (p *Player) SetPermission(role permission.Role) {
	p.perm = role
	p.session().SendAbilities(p)
	if role.Level == permission.LevelCustom {
		if role.HasAbility(permission.AbilityInvisible) {
			p.SetInvisible()
		} else {
			p.SetVisible()
		}
	}
}

// IsOp returns true if the player has the operator commands ability.
func (p *Player) IsOp() bool {
	return p.perm.HasAbility(permission.AbilityOperatorCommands)
}

// HasPermission returns true if the player has the ability passed.
func (p *Player) HasPermission(a permission.Ability) bool {
	return p.perm.HasAbility(a)
}
