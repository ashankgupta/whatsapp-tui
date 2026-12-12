package whatsapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

// GroupMember is one participant of a group.
type GroupMember struct {
	Key        string // phone number when known, else the full JID
	JID        string // the JID to mention: LID or phone-number JID, as the group addresses them
	Admin      bool
	SuperAdmin bool
}

// Group is what /info shows and what @mentions complete from.
type Group struct {
	Name     string
	Topic    string
	Created  time.Time
	Owner    string // phone number or JID
	Announce bool   // only admins can send
	Members  []GroupMember
}

// GroupInfo fetches a group's details from WhatsApp.
func GroupInfo(ctx context.Context, client *whatsmeow.Client, chat string) (Group, error) {
	if client == nil || !client.IsConnected() {
		return Group{}, fmt.Errorf("not connected")
	}
	jid, err := types.ParseJID(chat)
	if err != nil || jid.Server != types.GroupServer {
		return Group{}, fmt.Errorf("%s is not a group", chat)
	}
	info, err := client.GetGroupInfo(ctx, jid)
	if err != nil {
		return Group{}, err
	}
	g := Group{
		Name:     info.Name,
		Topic:    strings.TrimSpace(info.Topic),
		Created:  info.GroupCreated,
		Announce: info.IsAnnounce,
	}
	switch {
	case !info.OwnerPN.IsEmpty():
		g.Owner = info.OwnerPN.User
	case !info.OwnerJID.IsEmpty():
		g.Owner = keyForJID(ctx, client, info.OwnerJID)
	}
	for _, p := range info.Participants {
		key := ""
		if !p.PhoneNumber.IsEmpty() {
			key = p.PhoneNumber.User
		} else {
			key = keyForJID(ctx, client, p.JID)
		}
		g.Members = append(g.Members, GroupMember{
			Key: key, JID: p.JID.ToNonAD().String(), Admin: p.IsAdmin || p.IsSuperAdmin, SuperAdmin: p.IsSuperAdmin,
		})
	}
	return g, nil
}
