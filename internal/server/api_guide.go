package server

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/avrilogic/sendeplan/gen/sendeplan/v1"
	"github.com/avrilogic/sendeplan/internal/guide"
	"github.com/avrilogic/sendeplan/internal/magentatv"
	"github.com/avrilogic/sendeplan/internal/tvh"
	"github.com/avrilogic/sendeplan/internal/tvlink"
)

// view is what every guide answer needs besides the guide: what can be
// watched and recorded, and what is being recorded.
type view struct {
	watch      bool
	recordable map[string]string // line-up id → tvheadend channel name
	recs       map[string]v1.RecordingState
}

func recKey(channelID string, start time.Time) string {
	return fmt.Sprintf("%s@%d", channelID, start.Unix())
}

func (s *Server) view(ctx context.Context) view {
	st, _ := s.Store.Settings(ctx)
	v := view{watch: s.Live.Available() && st.LiveMax > 0, recs: map[string]v1.RecordingState{}}
	if !s.Link.On(ctx) {
		return v
	}
	// As last known: a hung tvheadend must not hold up the guide.
	recordable, recs := s.Link.Marks(ctx)
	v.recordable = recordable
	for _, r := range recs {
		id := s.Link.LineupID(r.Channel)
		if id == "" {
			continue
		}
		v.recs[recKey(id, r.Start)] = recState(r)
	}
	return v
}

func recState(r tvh.Recording) v1.RecordingState {
	if r.Running() {
		return v1.RecordingState_RECORDING_STATE_RECORDING
	}
	return v1.RecordingState_RECORDING_STATE_SCHEDULED
}

func (v view) channel(c *magentatv.Channel) *v1.Channel {
	out := &v1.Channel{Id: c.ID, Number: int32(guide.Number(c.Number)), Name: c.Name, Logo: c.Logo,
		Recordable: v.recordable[c.ID] != ""}
	if out.Number == 1<<30 {
		out.Number = 0
	}
	if s := c.Free(); s != nil {
		out.Hd = s.HD
		out.Watchable = v.watch
	}
	return out
}

// short is a broadcast for lists.
func (v view) short(channelID string, p *magentatv.Programme) *v1.Programme {
	if p == nil {
		return nil
	}
	return &v1.Programme{
		Id: p.ID, ChannelId: channelID, Title: p.Title, Subtitle: p.SubTitle,
		Start: ts(p.Start), Stop: ts(p.Stop), Genres: p.Genres, Image: p.Image,
		Recording: v.recs[recKey(channelID, p.Start)],
	}
}

// full is a broadcast with everything.
func (v view) full(channelID string, p *magentatv.Programme) *v1.Programme {
	out := v.short(channelID, p)
	out.Description = p.Description
	out.Season, out.Episode = int32(p.Season), int32(p.Episode)
	out.Actors, out.Directors, out.Producers, out.Writers = p.Actors, p.Directors, p.Producers, p.Writers
	out.Country, out.Year = p.Country, int32(p.Year)
	out.Rerun, out.Live = p.Rerun, p.Live
	return out
}

// excerpt is the start of a description, cut at a word.
func excerpt(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := string(r[:n])
	if i := strings.LastIndexAny(cut, " \n"); i > n/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,.;:-") + " …"
}

func (s *Server) ListChannels(ctx context.Context, _ *connect.Request[v1.ListChannelsRequest]) (*connect.Response[v1.ListChannelsResponse], error) {
	v := s.view(ctx)
	out := &v1.ListChannelsResponse{Fetched: ts(s.Guide.Data().At)}
	for _, c := range s.Guide.Channels() {
		out.Channels = append(out.Channels, v.channel(c))
	}
	return connect.NewResponse(out), nil
}

func (s *Server) Now(ctx context.Context, req *connect.Request[v1.NowRequest]) (*connect.Response[v1.NowResponse], error) {
	at := s.now()
	if req.Msg.At != nil {
		at = req.Msg.At.AsTime()
	}
	v := s.view(ctx)
	out := &v1.NowResponse{At: ts(at)}
	for _, c := range s.Guide.Channels() {
		cur, next := s.Guide.At(c.ID, at)
		out.Entries = append(out.Entries, &v1.NowEntry{ChannelId: c.ID, Current: v.short(c.ID, cur), Next: v.short(c.ID, next)})
	}
	return connect.NewResponse(out), nil
}

const maxSpan = 48 * time.Hour

func span(from, to interface{ AsTime() time.Time }, valid bool) (time.Time, time.Time, error) {
	if !valid {
		return time.Time{}, time.Time{}, invalid("from and to are needed")
	}
	a, b := from.AsTime(), to.AsTime()
	if !b.After(a) || b.Sub(a) > maxSpan {
		return a, b, invalid("to must be after from, at most 48 hours")
	}
	return a, b, nil
}

func (s *Server) Grid(ctx context.Context, req *connect.Request[v1.GridRequest]) (*connect.Response[v1.GridResponse], error) {
	from, to, err := span(req.Msg.From, req.Msg.To, req.Msg.From != nil && req.Msg.To != nil)
	if err != nil {
		return nil, err
	}
	v := s.view(ctx)
	out := &v1.GridResponse{}
	for _, c := range s.Guide.Channels() {
		row := &v1.GridRow{ChannelId: c.ID}
		progs := s.Guide.Range(c.ID, from, to)
		for i := range progs {
			p := v.short(c.ID, &progs[i])
			p.Image = "" // the grid shows no pictures
			row.Programmes = append(row.Programmes, p)
		}
		out.Rows = append(out.Rows, row)
	}
	return connect.NewResponse(out), nil
}

func (s *Server) ChannelGuide(ctx context.Context, req *connect.Request[v1.ChannelGuideRequest]) (*connect.Response[v1.ChannelGuideResponse], error) {
	m := req.Msg
	from, to, err := span(m.From, m.To, m.From != nil && m.To != nil)
	if err != nil {
		return nil, err
	}
	c := s.Guide.Channel(m.ChannelId)
	if c == nil || !s.Guide.Enabled(c) {
		return nil, notFound("no such channel")
	}
	v := s.view(ctx)
	out := &v1.ChannelGuideResponse{}
	progs := s.Guide.Range(c.ID, from, to)
	for i := range progs {
		p := v.short(c.ID, &progs[i])
		p.Description = excerpt(progs[i].Description, 220)
		out.Programmes = append(out.Programmes, p)
	}
	return connect.NewResponse(out), nil
}

func (s *Server) Search(ctx context.Context, req *connect.Request[v1.SearchRequest]) (*connect.Response[v1.SearchResponse], error) {
	m := req.Msg
	limit := int(m.Limit)
	if limit <= 0 {
		limit = 200
	}
	limit = min(limit, 500)
	now := s.now()
	hits, more := s.Guide.Search(guide.Query{Text: m.Query, Genre: m.Genre, Descriptions: m.Descriptions, Limit: limit}, now)
	v := s.view(ctx)
	out := &v1.SearchResponse{Truncated: more}
	for _, h := range hits {
		p := v.short(h.Channel.ID, h.P)
		p.Description = excerpt(h.P.Description, 220)
		out.Hits = append(out.Hits, p)
	}
	for _, g := range s.Guide.Genres(now, 3) {
		out.Genres = append(out.Genres, &v1.GenreCount{Genre: g.Genre, Count: int32(g.Count)})
	}
	return connect.NewResponse(out), nil
}

func (s *Server) GetProgramme(ctx context.Context, req *connect.Request[v1.GetProgrammeRequest]) (*connect.Response[v1.GetProgrammeResponse], error) {
	c := s.Guide.Channel(req.Msg.ChannelId)
	if c == nil || !s.Guide.Enabled(c) {
		return nil, notFound("no such channel")
	}
	p := s.Guide.Find(c.ID, req.Msg.Id)
	if p == nil {
		return nil, notFound("no such broadcast")
	}
	v := s.view(ctx)
	out := &v1.GetProgrammeResponse{Programme: v.full(c.ID, p)}
	for _, h := range s.Guide.OtherDates(p, s.now(), 12) {
		out.OtherDates = append(out.OtherDates, v.short(h.Channel.ID, h.P))
	}
	return connect.NewResponse(out), nil
}

func (s *Server) ListRecordings(ctx context.Context, _ *connect.Request[v1.ListRecordingsRequest]) (*connect.Response[v1.ListRecordingsResponse], error) {
	recs, err := s.Link.Recordings(ctx)
	if errors.Is(err, tvlink.ErrOff) {
		return connect.NewResponse(&v1.ListRecordingsResponse{}), nil
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeUnavailable, err)
	}
	out := &v1.ListRecordingsResponse{}
	for _, r := range recs {
		id := s.Link.LineupID(r.Channel)
		rec := &v1.Recording{Id: r.UUID, ChannelId: id, ChannelName: s.Link.ChannelName(r.Channel),
			Title: r.Title, Subtitle: r.Subtitle, Start: ts(r.Start), Stop: ts(r.Stop), State: recState(r)}
		if id != "" {
			if p := s.Guide.FindAt(id, r.Start); p != nil {
				rec.ProgrammeId = p.ID
			}
		}
		out.Recordings = append(out.Recordings, rec)
	}
	return connect.NewResponse(out), nil
}

func (s *Server) Record(ctx context.Context, req *connect.Request[v1.RecordRequest]) (*connect.Response[v1.RecordResponse], error) {
	p := s.Guide.Find(req.Msg.ChannelId, req.Msg.ProgrammeId)
	if p == nil {
		return nil, notFound("no such broadcast")
	}
	if !p.Stop.After(s.now()) {
		return nil, invalid("the broadcast is over")
	}
	err := s.Link.Record(ctx, req.Msg.ChannelId, p.Start)
	switch {
	case errors.Is(err, tvlink.ErrOff):
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	case errors.Is(err, tvh.ErrNoEvent):
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	case err != nil:
		return nil, connect.NewError(connect.CodeUnavailable, err)
	}
	return connect.NewResponse(&v1.RecordResponse{}), nil
}

func (s *Server) RemoveRecording(ctx context.Context, req *connect.Request[v1.RemoveRecordingRequest]) (*connect.Response[v1.RemoveRecordingResponse], error) {
	if err := s.Link.Remove(ctx, req.Msg.Id); err != nil {
		return nil, connect.NewError(connect.CodeUnavailable, err)
	}
	return connect.NewResponse(&v1.RemoveRecordingResponse{}), nil
}
