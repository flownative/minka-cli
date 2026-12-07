package api

import (
	"context"
	"net/http"
	"net/url"
)

// CreateAreaInput is a new area: its name, and the description and the
// category of the organization's list where given.
type CreateAreaInput struct {
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	Category    *string `json:"category,omitempty"`
}

// CreateArea starts an area, and answers with it as the list of areas
// shows it.
func (c *Client) CreateArea(ctx context.Context, input CreateAreaInput) (Result[Area], error) {
	return request[Area](ctx, c, http.MethodPost, "/areas", input)
}

// AddAreaMember takes somebody of the organization into an area. The
// answer is the member as the list of people shows them: 201 where they are
// new in the area, 200 where they were in it already.
func (c *Client) AddAreaMember(ctx context.Context, areaID, personID string) (Result[AreaMember], error) {
	return request[AreaMember](ctx, c, http.MethodPost, areaPath(areaID)+"/people", struct {
		PersonID string `json:"personId"`
	}{personID})
}

// RemoveAreaMember takes somebody out of an area, the agents acting for
// them with them.
func (c *Client) RemoveAreaMember(ctx context.Context, areaID, personID string) error {
	_, err := request[struct{}](ctx, c, http.MethodDelete, areaPath(areaID)+"/people/"+url.PathEscape(personID), nil)
	return err
}

// AreaTool is a tool of any type as the area page lists it.
type AreaTool struct {
	ID       string `json:"id"`
	AreaID   string `json:"areaId"`
	Type     string `json:"type"` // such as "board", "chat" or "files"
	Title    string `json:"title"`
	Position int    `json:"position"` // from 1, counting the tools the reader sees
	AppURL   string `json:"appUrl"`
}

// AreaTools lists every tool of an area in the order of its page.
func (c *Client) AreaTools(ctx context.Context, areaID string) (Result[[]AreaTool], error) {
	return request[[]AreaTool](ctx, c, http.MethodGet, areaPath(areaID)+"/tools", nil)
}

// AddAreaToolInput is a new tool: its type, as the API names it, and its
// title.
type AddAreaToolInput struct {
	Type  string `json:"type"`
	Title string `json:"title"`
}

// AddAreaTool puts a new tool at the end of the area page.
func (c *Client) AddAreaTool(ctx context.Context, areaID string, input AddAreaToolInput) (Result[AreaTool], error) {
	return request[AreaTool](ctx, c, http.MethodPost, areaPath(areaID)+"/tools", input)
}

// RenameAreaTool gives a tool of any type a new title.
func (c *Client) RenameAreaTool(ctx context.Context, areaID, toolID, title string) (Result[AreaTool], error) {
	return request[AreaTool](ctx, c, http.MethodPatch, areaToolPath(areaID, toolID), struct {
		Title string `json:"title"`
	}{title})
}

// MoveAreaToolInput names the neighbour a tool goes next to; with neither,
// it goes in front.
type MoveAreaToolInput struct {
	PreviousToolID string `json:"previousToolId,omitempty"`
	NextToolID     string `json:"nextToolId,omitempty"`
}

// MoveAreaTool puts a tool elsewhere on the area page, and answers with
// it and its new position.
func (c *Client) MoveAreaTool(ctx context.Context, areaID, toolID string, input MoveAreaToolInput) (Result[AreaTool], error) {
	return request[AreaTool](ctx, c, http.MethodPost, areaToolPath(areaID, toolID)+"/moves", input)
}

// TrashAreaTool puts a tool in the trash of its area, from where only
// the web brings it back.
func (c *Client) TrashAreaTool(ctx context.Context, areaID, toolID string) error {
	_, err := request[struct{}](ctx, c, http.MethodDelete, areaToolPath(areaID, toolID), nil)
	return err
}

func areaPath(areaID string) string {
	return "/areas/" + url.PathEscape(areaID)
}

func areaToolPath(areaID, toolID string) string {
	return areaPath(areaID) + "/tools/" + url.PathEscape(toolID)
}
