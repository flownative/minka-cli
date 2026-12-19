package fakeapi

import (
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ForwardsTool is a tool of mails forwarded into an area, which only an
// import brings.
type ForwardsTool struct {
	ID     string
	AreaID string
	Title  string
}

// TrashedTool is a tool taken out of its area, which only the web brings
// back.
type TrashedTool struct {
	ID        string
	AreaID    string
	Type      string
	Title     string
	TrashedAt time.Time
	TrashedBy string // person ID
	seq       int
}

// maxToolTitleLength counts characters, as Minka does.
const maxToolTitleLength = 200

// addableToolTypes are the types the area page offers a button for, in the
// order Minka names them; forwards, which only an import brings, is none.
var addableToolTypes = []string{"board", "chat", "posts", "todos", "checkins", "calendar", "decisions", "files"}

// areaTool is a tool of any type as the list of an area's tools sees it.
type areaTool struct {
	id, areaID, toolType, appURL string
	title                        *string
	inUse                        bool
	shownToClients               bool
	trash                        func()
}

// createArea starts an area as the web does: the creator joins it, and an
// agent brings the person it acts for along. A client of the organization,
// and an agent working for one, starts none.
func (s *Server) createArea(w http.ResponseWriter, r *http.Request, person *Person) {
	fields, ok := readBody(w, r)
	if !ok {
		return
	}
	// Each field is read and judged before the next one is read, so a later
	// field that is no text does not hide what is wrong with an earlier one.
	name, ok := stringField(w, fields, "name")
	if !ok || !validAreaName(w, valueOr(name, "")) {
		return
	}
	description, ok := stringField(w, fields, "description")
	if !ok {
		return
	}
	if utf8.RuneCountInString(phpTrim(valueOr(description, ""))) > maxAreaDescriptionLength {
		unprocessable(w, "areaDescriptionTooLong", tooLongMessage("The description of an area is", maxAreaDescriptionLength))
		return
	}
	category, ok := stringField(w, fields, "category")
	if !ok {
		return
	}
	filedUnder := ""
	if category != nil && strings.TrimSpace(*category) != "" {
		index := slices.IndexFunc(s.AreaCategories, func(one string) bool {
			return strings.EqualFold(one, strings.TrimSpace(*category))
		})
		if index < 0 {
			unprocessable(w, "areaCategoryUnknown", "The organization files no areas under a category of this name.")
			return
		}
		filedUnder = s.AreaCategories[index]
	}
	if s.isAClient(person.ID) {
		writeJSON(w, http.StatusForbidden, errorBody("organizationTeamOnly", "Only someone on the team of the organization starts an area, and an agent only together with the person it acts for."))
		return
	}

	members := []string{person.ID}
	if person.PrincipalID != "" {
		members = append(members, person.PrincipalID)
	}
	area := &Area{
		ID: newID(), Name: phpTrim(*name), Description: phpTrim(valueOr(description, "")),
		MemberIDs: members, Category: filedUnder, WithoutClientAccess: true,
	}
	s.Areas = append(s.Areas, area)
	writeJSON(w, http.StatusCreated, s.areaResource(area, person))
}

func valueOr(value *string, otherwise string) string {
	if value == nil {
		return otherwise
	}
	return *value
}

// addAreaMember takes somebody of the organization into an area. Who is
// in already is answered with 200, also in an archived area; what keeps
// anybody else out is told in the order of Minka's handler.
func (s *Server) addAreaMember(w http.ResponseWriter, r *http.Request, person *Person) {
	area := s.visibleArea(r.PathValue("areaId"), person)
	if area == nil || s.isAClient(person.ID) {
		notFound(w)
		return
	}
	fields, ok := readBody(w, r)
	if !ok {
		return
	}
	personID, ok := stringField(w, fields, "personId")
	if !ok {
		return
	}
	if personID == nil {
		unprocessable(w, "personIdMissing", "Adding someone needs the person to add.")
		return
	}
	added := s.People[*personID]
	if added != nil && !added.Retired && slices.Contains(area.MemberIDs, added.ID) {
		writeJSON(w, http.StatusOK, s.memberResource(area.ID, added))
		return
	}
	switch {
	case !uuidPattern.MatchString(*personID) || added == nil:
		unprocessable(w, "personNotAnOrganizationMember", "Only someone who belongs to the organization joins one of its areas.")
	case s.refusedAsArchived(w, area):
	case added.Retired:
		unprocessable(w, "agentRetired", "An agent that has left service joins no area.")
	case added.Client && area.WithoutClientAccess:
		unprocessable(w, "areaWithoutClientAccess", "A client joins only an area that works with clients.")
	case added.PrincipalID != "" && !slices.Contains(area.MemberIDs, added.PrincipalID):
		unprocessable(w, "principalNotAnAreaMember", "An agent joins only an area the person it acts for is in.")
	default:
		area.MemberIDs = append(area.MemberIDs, added.ID)
		writeJSON(w, http.StatusCreated, s.memberResource(area.ID, added))
	}
}

// removeAreaMember takes somebody out of an area, and the agents acting
// for them with them. Anybody may leave, also an archived area and also a
// client; taking out somebody else is the team's, and the last human of the
// team stays.
func (s *Server) removeAreaMember(w http.ResponseWriter, r *http.Request, person *Person) {
	area := s.visibleArea(r.PathValue("areaId"), person)
	removedID := r.PathValue("personId")
	if area == nil || !slices.Contains(area.MemberIDs, removedID) {
		notFound(w)
		return
	}
	leaving := removedID == person.ID
	if !leaving && s.refusedAsArchived(w, area) {
		return
	}
	if !leaving && s.isAClient(person.ID) {
		notFound(w)
		return
	}
	goes := func(id string) bool {
		return id == removedID || s.People[id] != nil && s.People[id].PrincipalID == removedID
	}
	if !slices.ContainsFunc(area.MemberIDs, func(id string) bool { return !goes(id) && s.isOnTheHumanTeam(id) }) {
		unprocessable(w, "lastAreaMember", "An area keeps at least one other human on its team.")
		return
	}
	area.MemberIDs = slices.DeleteFunc(area.MemberIDs, goes)
	w.WriteHeader(http.StatusNoContent)
}

// isOnTheHumanTeam is a human who works on the team, not as a client.
func (s *Server) isOnTheHumanTeam(personID string) bool {
	member := s.People[personID]
	return member != nil && member.PrincipalID == "" && !member.Client
}

// areaTools lists the tools of an area in the order of its page; a
// client sees those shown to clients.
func (s *Server) areaTools(w http.ResponseWriter, r *http.Request, person *Person) {
	area := s.visibleArea(r.PathValue("areaId"), person)
	if area == nil {
		notFound(w)
		return
	}
	list := []any{}
	for i, tool := range s.visibleTools(area, person) {
		list = append(list, toolOfAnAreaResource(tool, i+1))
	}
	writeJSON(w, http.StatusOK, list)
}

// addAreaTool puts a new tool at the end of the area page, filled as
// the web fills it.
func (s *Server) addAreaTool(w http.ResponseWriter, r *http.Request, person *Person) {
	area := s.areaOfTheTeam(r, person)
	if area == nil {
		notFound(w)
		return
	}
	fields, ok := readBody(w, r)
	if !ok {
		return
	}
	toolType, ok := stringField(w, fields, "type")
	if !ok {
		return
	}
	if !slices.Contains(addableToolTypes, valueOr(toolType, "")) {
		unprocessable(w, "toolTypeUnknown", `A tool is one of the types "board", "chat", "posts", "todos", "checkins", "calendar", "decisions", "files".`)
		return
	}
	title, ok := stringField(w, fields, "title")
	if !ok || !validToolTitle(w, valueOr(title, "")) || s.refusedAsArchived(w, area) {
		return
	}

	s.placeTools(area, s.orderedTools(area))
	id := s.addToolOfType(area.ID, *toolType, phpTrim(*title))
	area.ToolOrder = append(area.ToolOrder, id)
	s.answerWithTool(w, http.StatusCreated, area, person, id)
}

// addToolOfType makes a tool as the web makes it: a board with its system
// columns, a Decisions tool with a status per role.
func (s *Server) addToolOfType(areaID, toolType, title string) string {
	id := newID()
	switch toolType {
	case "board":
		s.Boards = append(s.Boards, &Board{ID: id, AreaID: areaID, Title: title, Columns: []*Column{
			{ID: newID(), Type: "triage"}, {ID: newID(), Type: "not_now"}, {ID: newID(), Type: "done"},
		}})
	case "chat":
		s.Chats = append(s.Chats, &Chat{ID: id, AreaID: areaID, Name: title, ReadMarks: map[string]int{}})
	case "posts":
		s.PostsTools = append(s.PostsTools, &PostsTool{ID: id, AreaID: areaID, Title: title})
	case "todos":
		s.TodosTools = append(s.TodosTools, &TodosTool{ID: id, AreaID: areaID, Title: title})
	case "checkins":
		s.CheckinsTools = append(s.CheckinsTools, &CheckinsTool{ID: id, AreaID: areaID, Title: title})
	case "calendar":
		s.Calendars = append(s.Calendars, &CalendarTool{ID: id, AreaID: areaID, Title: title})
	case "decisions":
		tool := NewDecisionsTool(areaID, title)
		tool.ID, tool.ShownToClients = id, false
		s.DecisionsTools = append(s.DecisionsTools, tool)
	case "files":
		s.FilesTools = append(s.FilesTools, &FilesTool{ID: id, AreaID: areaID, Title: title})
	}
	return id
}

// renameAreaTool renames a tool of any type, forwards included.
func (s *Server) renameAreaTool(w http.ResponseWriter, r *http.Request, person *Person) {
	area, tool := s.toolOfTheTeam(r, person)
	if tool == nil {
		notFound(w)
		return
	}
	fields, ok := readBody(w, r)
	if !ok {
		return
	}
	title, ok := stringField(w, fields, "title")
	if !ok {
		return
	}
	if title == nil {
		unprocessable(w, "nothingToChange", `The body names no "title".`)
		return
	}
	if !validToolTitle(w, *title) || s.refusedAsArchived(w, area) {
		return
	}
	*tool.title = phpTrim(*title)
	s.answerWithTool(w, http.StatusOK, area, person, tool.id)
}

// moveAreaTool puts a tool right after the previous one named, else right
// before the next one, else in front. With both, the next one is only
// checked.
func (s *Server) moveAreaTool(w http.ResponseWriter, r *http.Request, person *Person) {
	area, tool := s.toolOfTheTeam(r, person)
	if tool == nil {
		notFound(w)
		return
	}
	fields, ok := readBody(w, r)
	if !ok {
		return
	}
	visible := s.visibleTools(area, person)
	var neighbours [2]string
	for i, name := range []string{"previousToolId", "nextToolId"} {
		value, ok := stringField(w, fields, name)
		if !ok {
			return
		}
		if value == nil || *value == "" {
			continue
		}
		if *value == tool.id || !slices.ContainsFunc(visible, func(one *areaTool) bool { return one.id == *value }) {
			unprocessable(w, "toolPlaceUnknown", "A neighbor of a move is another tool of the same area.")
			return
		}
		neighbours[i] = *value
	}
	if s.refusedAsArchived(w, area) {
		return
	}

	order := slices.DeleteFunc(s.orderedTools(area), func(one *areaTool) bool { return one.id == tool.id })
	at := 0
	switch previous, next := neighbours[0], neighbours[1]; {
	case previous != "":
		at = slices.IndexFunc(order, func(one *areaTool) bool { return one.id == previous }) + 1
	case next != "":
		at = slices.IndexFunc(order, func(one *areaTool) bool { return one.id == next })
	}
	s.placeTools(area, slices.Insert(order, at, tool))
	s.answerWithTool(w, http.StatusOK, area, person, tool.id)
}

// trashAreaTool puts a tool in the trash of its area, from where only
// the web brings it back.
func (s *Server) trashAreaTool(w http.ResponseWriter, r *http.Request, person *Person) {
	area, tool := s.toolOfTheTeam(r, person)
	if tool == nil {
		notFound(w)
		return
	}
	if s.refusedAsArchived(w, area) {
		return
	}
	tool.trash()
	s.trashSeq++
	s.TrashedTools = append(s.TrashedTools, &TrashedTool{
		ID: tool.id, AreaID: area.ID, Type: tool.toolType, Title: *tool.title,
		TrashedAt: s.now, TrashedBy: person.ID, seq: s.trashSeq,
	})
	w.WriteHeader(http.StatusNoContent)
}

// trashedToolEntries are the rows of the trash for the tools of an area.
func (s *Server) trashedToolEntries(area *Area) []trashRow {
	var rows []trashRow
	for _, trashed := range s.TrashedTools {
		if trashed.AreaID != area.ID {
			continue
		}
		rows = append(rows, trashRow{trashed.TrashedAt, trashed.seq, map[string]any{
			"kind": "tool", "id": trashed.ID, "title": trashed.Title, "toolType": trashed.Type,
			"board": nil, "column": nil,
			"trashedAt": timestampOrNil(nilIfZero(trashed.TrashedAt)), "trashedBy": s.personReferenceOrNil(trashed.TrashedBy),
			"restorable": false, "blockedBy": nil,
			"appUrl": s.URL + "/areas/" + area.ID + "/trash",
		}})
	}
	return rows
}

// areaOfTheTeam is the area of the address for somebody on its team; a
// client is told what an outsider is told.
func (s *Server) areaOfTheTeam(r *http.Request, person *Person) *Area {
	area := s.visibleArea(r.PathValue("areaId"), person)
	if area == nil || s.isAClient(person.ID) {
		return nil
	}
	return area
}

// toolOfTheTeam is the tool of the address among the tools its area lists.
func (s *Server) toolOfTheTeam(r *http.Request, person *Person) (*Area, *areaTool) {
	area := s.areaOfTheTeam(r, person)
	if area == nil {
		return nil, nil
	}
	for _, tool := range s.visibleTools(area, person) {
		if tool.id == r.PathValue("toolId") {
			return area, tool
		}
	}
	return nil, nil
}

func (s *Server) answerWithTool(w http.ResponseWriter, status int, area *Area, person *Person, toolID string) {
	for i, tool := range s.visibleTools(area, person) {
		if tool.id == toolID {
			writeJSON(w, status, toolOfAnAreaResource(tool, i+1))
			return
		}
	}
	notFound(w)
}

func toolOfAnAreaResource(tool *areaTool, position int) map[string]any {
	return map[string]any{
		"id": tool.id, "areaId": tool.areaID, "type": tool.toolType, "title": *tool.title,
		"position": position, "appUrl": tool.appURL,
	}
}

// visibleTools are the tools in use a person sees on the area page, in its
// order; the positions count these alone.
func (s *Server) visibleTools(area *Area, person *Person) []*areaTool {
	client := s.isAClient(person.ID)
	var visible []*areaTool
	for _, tool := range s.orderedTools(area) {
		if tool.inUse && (tool.shownToClients || !client) {
			visible = append(visible, tool)
		}
	}
	return visible
}

// placeTools writes down the order of every tool of the area.
func (s *Server) placeTools(area *Area, tools []*areaTool) {
	area.ToolOrder = nil
	for _, tool := range tools {
		area.ToolOrder = append(area.ToolOrder, tool.id)
	}
}

// orderedTools are all tools of an area out of the trash, those its order
// names first.
func (s *Server) orderedTools(area *Area) []*areaTool {
	tools := s.toolsOf(area.ID)
	placed := func(tool *areaTool) int {
		if i := slices.Index(area.ToolOrder, tool.id); i >= 0 {
			return i
		}
		return len(area.ToolOrder)
	}
	slices.SortStableFunc(tools, func(a, b *areaTool) int { return placed(a) - placed(b) })
	return tools
}

// toolsOf gathers the tools of an area from the lists of every type, in the
// order of the types.
func (s *Server) toolsOf(areaID string) []*areaTool {
	var tools []*areaTool
	for _, b := range s.Boards {
		if b.AreaID == areaID && !b.Trashed {
			tools = append(tools, &areaTool{id: b.ID, areaID: areaID, toolType: "board", appURL: s.boardURL(b), title: &b.Title, inUse: true,
				trash: func() { b.Trashed = true }})
		}
	}
	for _, c := range s.Chats {
		if !c.isConversation() && c.AreaID == areaID {
			tools = append(tools, &areaTool{id: c.ID, areaID: areaID, toolType: "chat", appURL: s.URL + "/areas/" + areaID + "/chats/" + c.ID, title: &c.Name, inUse: true,
				trash: func() { s.Chats = slices.DeleteFunc(s.Chats, func(one *Chat) bool { return one == c }) }})
		}
	}
	for _, t := range s.PostsTools {
		if t.AreaID == areaID {
			tools = append(tools, &areaTool{id: t.ID, areaID: areaID, toolType: "posts", appURL: s.postsToolURL(t), title: &t.Title, inUse: !t.Archived, shownToClients: t.ShownToClients,
				trash: func() { s.PostsTools = slices.DeleteFunc(s.PostsTools, func(one *PostsTool) bool { return one == t }) }})
		}
	}
	for _, t := range s.TodosTools {
		if t.AreaID == areaID && !t.Trashed {
			tools = append(tools, &areaTool{id: t.ID, areaID: areaID, toolType: "todos", appURL: s.todosToolURL(t), title: &t.Title, inUse: !t.Archived,
				trash: func() { t.Trashed = true }})
		}
	}
	for _, t := range s.CheckinsTools {
		if t.AreaID == areaID && !t.Trashed {
			tools = append(tools, &areaTool{id: t.ID, areaID: areaID, toolType: "checkins", appURL: s.checkinsToolURL(t), title: &t.Title, inUse: !t.Archived,
				trash: func() { t.Trashed = true }})
		}
	}
	for _, t := range s.FilesTools {
		if t.AreaID == areaID {
			tools = append(tools, &areaTool{id: t.ID, areaID: areaID, toolType: "files", appURL: s.filesToolURL(t), title: &t.Title, inUse: true, shownToClients: t.ShownToClients,
				trash: func() { s.FilesTools = slices.DeleteFunc(s.FilesTools, func(one *FilesTool) bool { return one == t }) }})
		}
	}
	for _, t := range s.ForwardsTools {
		if t.AreaID == areaID {
			tools = append(tools, &areaTool{id: t.ID, areaID: areaID, toolType: "forwards", appURL: s.URL + "/areas/" + areaID + "/forwards/" + t.ID, title: &t.Title, inUse: true,
				trash: func() {
					s.ForwardsTools = slices.DeleteFunc(s.ForwardsTools, func(one *ForwardsTool) bool { return one == t })
				}})
		}
	}
	for _, t := range s.Calendars {
		if t.AreaID == areaID {
			tools = append(tools, &areaTool{id: t.ID, areaID: areaID, toolType: "calendar", appURL: s.calendarURL(t), title: &t.Title, inUse: !t.Archived, shownToClients: t.ShownToClients,
				trash: func() { s.Calendars = slices.DeleteFunc(s.Calendars, func(one *CalendarTool) bool { return one == t }) }})
		}
	}
	for _, t := range s.DecisionsTools {
		if t.AreaID == areaID {
			tools = append(tools, &areaTool{id: t.ID, areaID: areaID, toolType: "decisions", appURL: s.decisionsToolURL(t), title: &t.Title, inUse: !t.Archived, shownToClients: t.ShownToClients,
				trash: func() {
					s.DecisionsTools = slices.DeleteFunc(s.DecisionsTools, func(one *DecisionsTool) bool { return one == t })
				}})
		}
	}
	return tools
}

// validToolTitle refuses a title as Minka refuses a name: too long, with a
// control character, or empty once trimmed.
func validToolTitle(w http.ResponseWriter, title string) bool {
	title = phpTrim(title)
	switch {
	case utf8.RuneCountInString(title) > maxToolTitleLength:
		unprocessable(w, "toolTitleTooLong", tooLongMessage("The title of a tool is", maxToolTitleLength))
	case strings.IndexFunc(title, unicode.IsControl) >= 0:
		unprocessable(w, "toolTitleHasControlCharacters", "The title of a tool can’t contain control characters.")
	case title == "":
		unprocessable(w, "toolTitleMissing", "A tool needs a title.")
	default:
		return true
	}
	return false
}
