package polls

import (
	"context"

	"github.com/pretendgineering/famlogic/server/internal/policy"
)

// ReadOnlyOn lists the polls on one host as someone who may only look: nothing is voted, closed or changed, and
// what the results show follows the poll's own rules, so an anonymous poll stays anonymous and a poll whose
// results wait until it closes shows none until then. It skips the audience check on purpose: the caller (Chat
// Supervision) has already decided that this reader may see this host and which polls fall inside what they may read.
func (s *Service) ReadOnlyOn(ctx context.Context, group, kind, hostID string) ([]Poll, error) {
	if kind == "" {
		kind = HostKindRecord
	}
	recs, err := s.Records.ListUnfiltered(ctx, group, Family)
	if err != nil {
		return nil, err
	}
	var out []Poll
	for _, r := range recs {
		if str(r.Payload, "kind") != "poll" || str(r.Payload, "host") != hostID || hostKindOf(r.Payload) != kind {
			continue
		}
		pl, err := s.view(ctx, Actor{GroupID: group}, r, "")
		if err != nil {
			return nil, err
		}
		pl.CanVote, pl.CanClose = false, false
		out = append(out, pl)
	}
	return out, nil
}

// DropFromAudience takes one person out of the audience of every poll on a host, leaving everyone else as they
// were. A person who leaves a conversation stops seeing its polls, while people who joined later still do not
// see polls that came before them.
func (s *Service) DropFromAudience(ctx context.Context, group, hostID, membership string) error {
	recs, err := s.Records.ListUnfiltered(ctx, group, Family)
	if err != nil {
		return err
	}
	for _, r := range recs {
		if str(r.Payload, "kind") != "poll" || str(r.Payload, "host") != hostID || r.Audience.Kind != policy.AudienceSelected {
			continue
		}
		keep := make([]string, 0, len(r.Audience.IDs))
		for _, id := range r.Audience.IDs {
			if id != membership {
				keep = append(keep, id)
			}
		}
		if len(keep) == len(r.Audience.IDs) {
			continue
		}
		if err := s.Records.AlignTo(ctx, group, r.OwnerID, r.Class, policy.Audience{Kind: policy.AudienceSelected, IDs: keep}, []string{r.ID}); err != nil {
			return err
		}
	}
	return nil
}

// RemoveOn deletes every poll on a host, for a host that has itself been removed.
func (s *Service) RemoveOn(ctx context.Context, group, hostID string, as Actor) error {
	recs, err := s.Records.ListUnfiltered(ctx, group, Family)
	if err != nil {
		return err
	}
	for _, r := range recs {
		if str(r.Payload, "kind") == "poll" && str(r.Payload, "host") == hostID {
			if err := s.Records.Delete(ctx, as, r.ID); err != nil {
				return err
			}
		}
	}
	return nil
}
