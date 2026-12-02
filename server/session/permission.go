package session

import (
	"github.com/df-mc/dragonfly/server/permission"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// protocolPermissionLevel converts a permission level to the value used in
// the UpdateAbilities and AdventureSettings packets.
func protocolPermissionLevel(l permission.Level) byte {
	switch l {
	case permission.LevelVisitor:
		return packet.PermissionLevelVisitor
	case permission.LevelOperator:
		return packet.PermissionLevelOperator
	case permission.LevelCustom:
		return packet.PermissionLevelCustom
	default:
		return packet.PermissionLevelMember
	}
}

// applyRoleAbilities removes abilities that the role does not grant. Game mode
// remains the baseline: a role can take abilities away, but cannot grant
// building or mining in a game mode that does not allow it.
func applyRoleAbilities(abilities uint32, allowed permission.Ability) uint32 {
	if !allowed.Has(permission.AbilityBuild) {
		abilities &^= protocol.AbilityBuild
	}
	if !allowed.Has(permission.AbilityMine) {
		abilities &^= protocol.AbilityMine
	}
	if !allowed.Has(permission.AbilityDoorsAndSwitches) {
		abilities &^= protocol.AbilityDoorsAndSwitches
	}
	if !allowed.Has(permission.AbilityOpenContainers) {
		abilities &^= protocol.AbilityOpenContainers
	}
	if !allowed.Has(permission.AbilityAttackPlayers) {
		abilities &^= protocol.AbilityAttackPlayers
	}
	if !allowed.Has(permission.AbilityAttackMobs) {
		abilities &^= protocol.AbilityAttackMobs
	}
	if allowed.Has(permission.AbilityOperatorCommands) {
		abilities |= protocol.AbilityOperatorCommands
	} else {
		abilities &^= protocol.AbilityOperatorCommands
	}
	if allowed.Has(permission.AbilityTeleport) {
		abilities |= protocol.AbilityTeleport
	} else {
		abilities &^= protocol.AbilityTeleport
	}
	return abilities
}

// actionPermissions converts the UpdateAbilities flags to the action
// permissions used by the AdventureSettings packet.
func actionPermissions(abilities uint32) uint32 {
	ap := uint32(packet.ActionPermissionDefault)
	if abilities&protocol.AbilityBuild != 0 {
		ap |= packet.ActionPermissionBuild
	}
	if abilities&protocol.AbilityMine != 0 {
		ap |= packet.ActionPermissionMine
	}
	if abilities&protocol.AbilityDoorsAndSwitches != 0 {
		ap |= packet.ActionPermissionDoorsAndSwitches
	}
	if abilities&protocol.AbilityOpenContainers != 0 {
		ap |= packet.ActionPermissionOpenContainers
	}
	if abilities&protocol.AbilityAttackPlayers != 0 {
		ap |= packet.ActionPermissionAttackPlayers
	}
	if abilities&protocol.AbilityAttackMobs != 0 {
		ap |= packet.ActionPermissionAttackMobs
	}
	if abilities&protocol.AbilityOperatorCommands != 0 {
		ap |= packet.ActionPermissionOperator
	}
	if abilities&protocol.AbilityTeleport != 0 {
		ap |= packet.ActionPermissionTeleport
	}
	return ap
}
