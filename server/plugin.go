package main

import (
	"fmt"
	"io"
	"net/http"
	"regexp"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"

	"github.com/Brightscout/mattermost-plugin-disable-dm/server/permissions"
	"github.com/Brightscout/mattermost-plugin-disable-dm/server/store"
)

// Plugin enforces member permissions on every post, edit and upload.
type Plugin struct {
	plugin.MattermostPlugin

	store       *store.Store
	permissions *permissions.Service
	router      http.Handler
}

func main() {
	plugin.ClientMain(&Plugin{})
}

// OnActivate sets the plugin up. It succeeds even if the policy cannot be read: an active plugin
// rejects posts until it can, while a plugin that failed to start would let everything through.
func (p *Plugin) OnActivate() error {
	p.store = store.New(p.API)
	p.permissions = permissions.New(p.API, p.store)
	p.router = p.newRouter()

	if _, err := p.store.Current(); err != nil {
		p.API.LogError("Could not load the permission policy. Members are blocked from posting until it can be read.", "error", err.Error())
	}
	return nil
}

// ServeHTTP serves the plugin's REST API.
func (p *Plugin) ServeHTTP(_ *plugin.Context, w http.ResponseWriter, r *http.Request) {
	p.router.ServeHTTP(w, r)
}

// MessageWillBePosted runs before any post is saved, whichever client or integration created it.
func (p *Plugin) MessageWillBePosted(_ *plugin.Context, post *model.Post) (*model.Post, string) {
	d := p.guard(func() permissions.Decision {
		return p.permissions.EvaluateCreate(post)
	})
	if d.Allowed() {
		return nil, ""
	}
	p.logFailure(d, post.UserId, post.ChannelId)
	if permissions.CarriesChannelText(post.Type) {
		p.revertChannelText(post)
	}
	p.notify(post, d)
	return nil, d.Reason.Message()
}

// MessageWillBeUpdated runs before an edit, pin or version restore is saved.
func (p *Plugin) MessageWillBeUpdated(c *plugin.Context, newPost, oldPost *model.Post) (*model.Post, string) {
	d := p.guard(func() permissions.Decision {
		// Webhooks and plugins have no session, and can only update their own posts.
		editor := oldPost.UserId
		if c != nil && c.SessionId != "" {
			session, appErr := p.API.GetSession(c.SessionId)
			if appErr != nil {
				return permissions.Decision{Reason: permissions.ReasonUnavailable, Err: appErr}
			}
			editor = session.UserId
		}
		return p.permissions.EvaluateUpdate(editor, newPost, oldPost)
	})
	if d.Allowed() {
		return newPost, ""
	}
	p.logFailure(d, oldPost.UserId, oldPost.ChannelId)
	return nil, d.Reason.Message()
}

// Mattermost puts the uploader and channel in the storage path. At this point the file is not
// attached to a post yet, and FileInfo.ChannelId is not always set.
var uploadPath = regexp.MustCompile(`/channels/([a-z0-9]{26})/users/([a-z0-9]{26})/`)

// FileWillBeUploaded rejects uploads to channels the uploader cannot post in.
func (p *Plugin) FileWillBeUploaded(_ *plugin.Context, info *model.FileInfo, _ io.Reader, _ io.Writer) (*model.FileInfo, string) {
	m := uploadPath.FindStringSubmatch(info.Path)
	if m == nil {
		// Uploads by the server or a plugin. Attaching one to a post is still checked.
		return nil, ""
	}
	channelID, userID := m[1], m[2]
	d := p.guard(func() permissions.Decision {
		return p.permissions.CanPostInChannel(userID, channelID)
	})
	if d.Allowed() {
		return nil, ""
	}
	p.logFailure(d, userID, channelID)
	return nil, d.Reason.Message()
}

// guard turns a panic into a denial. An unhandled panic would end the plugin process, after which
// Mattermost would stop calling these hooks and allow every post.
func (p *Plugin) guard(check func() permissions.Decision) (d permissions.Decision) {
	defer func() {
		if r := recover(); r != nil {
			d = permissions.Decision{Reason: permissions.ReasonUnavailable, Err: fmt.Errorf("panic: %v", r)}
		}
	}()
	return check()
}

func (p *Plugin) logFailure(d permissions.Decision, userID, channelID string) {
	if d.Err != nil {
		p.API.LogError("Permission check failed, so the action was blocked", "user_id", userID, "channel_id", channelID, "error", d.Err.Error())
	}
}

// notify explains the rejection in the channel. The web app and mobile apps mark a rejected post
// as failed without showing the reason.
func (p *Plugin) notify(post *model.Post, d permissions.Decision) {
	if post.GetProp(model.PostPropsFromWebhook) != nil || post.GetProp(model.PostPropsFromBot) != nil {
		return
	}
	p.API.SendEphemeralPost(post.UserId, &model.Post{
		ChannelId: post.ChannelId,
		RootId:    post.RootId,
		Message:   d.Reason.Message(),
	})
}

// revertChannelText restores a channel name, header or purpose. Mattermost saves the new value
// before posting the message that announces it, so rejecting the message alone would leave the
// text visible.
func (p *Plugin) revertChannelText(post *model.Post) {
	channel, appErr := p.API.GetChannel(post.ChannelId)
	if appErr != nil {
		p.API.LogError("Could not restore channel details", "channel_id", post.ChannelId, "error", appErr.Error())
		return
	}
	var field *string
	var suffix string
	switch post.Type {
	case model.PostTypeHeaderChange:
		field, suffix = &channel.Header, "header"
	case model.PostTypePurposeChange:
		field, suffix = &channel.Purpose, "purpose"
	case model.PostTypeDisplaynameChange:
		field, suffix = &channel.DisplayName, "displayname"
	}
	previous, ok := post.GetProp("old_" + suffix).(string)
	updated, _ := post.GetProp("new_" + suffix).(string)
	if !ok || *field != updated {
		return // Already changed again by someone else.
	}
	*field = previous
	if _, appErr := p.API.UpdateChannel(channel); appErr != nil {
		p.API.LogError("Could not restore channel details", "channel_id", post.ChannelId, "error", appErr.Error())
	}
}
