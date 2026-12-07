package webmaster

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/venomimonstro/Olya_poisk_new/internal/identity"
	"github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

// Inspection reflects durable database pointers, not a live index or HTTP probe.
type Inspection struct {
	URL                string
	Status             string
	Queue              string
	Attempts           int
	LastChecked, DueAt *time.Time
}

// InspectURL reads one exact normalized page inside a verified HTTPS property.
// The database independently derives the authorized origin from the session.
func (s Store) InspectURL(ctx context.Context, session, project, property, raw string) (Inspection, error) {
	digest, e := identity.SessionDigest(session)
	if e != nil || s.DB == nil || !uuidPattern.MatchString(project) || !uuidPattern.MatchString(property) {
		return Inspection{}, ErrProof
	}
	normalized, e := normalizePageURL(raw)
	if e != nil {
		return Inspection{}, e
	}
	out := Inspection{URL: normalized}
	e = s.DB.QueryRowContext(ctx, `SELECT status,queue_state,attempts,last_checked,due_at FROM workspace.inspect_url($1,$2::uuid,$3::uuid,$4)`, digest[:], project, property, normalized).Scan(&out.Status, &out.Queue, &out.Attempts, &out.LastChecked, &out.DueAt)
	if e != nil {
		return Inspection{}, e
	}
	switch out.Status {
	case "not_registered", "origin_blocked", "unknown", "discovered", "admin_blocked", "hidden", "published", "not_published":
	default:
		return Inspection{}, ErrProof
	}
	switch out.Queue {
	case "unknown":
		if out.Attempts != 0 || out.DueAt != nil {
			return Inspection{}, ErrProof
		}
	case "queued", "leased", "done", "failed", "paused":
		if out.DueAt == nil {
			return Inspection{}, ErrProof
		}
	default:
		return Inspection{}, ErrProof
	}
	if out.Attempts < 0 || out.Attempts > 5 {
		return Inspection{}, ErrProof
	}
	return out, nil
}

func (i Inspection) StatusLabel() string {
	switch i.Status {
	case "not_registered":
		return "Сайт не зарегистрирован в системе обхода"
	case "origin_blocked":
		return "Источник не допущен к индексации"
	case "unknown":
		return "URL пока неизвестен системе"
	case "discovered":
		return "URL известен, документ ещё не сохранён"
	case "admin_blocked":
		return "Публикация запрещена администратором"
	case "hidden":
		return "Документ скрыт после обхода"
	case "published":
		return "Разрешена публикация текущего указателя"
	case "not_published":
		return "Документ сохранён, публикация отсутствует или устарела"
	default:
		return "Неизвестно"
	}
}
func (i Inspection) QueueLabel() string {
	switch i.Queue {
	case "queued":
		return "В очереди"
	case "leased":
		return "В обработке"
	case "done":
		return "Обход завершён"
	case "failed":
		return "Лимит попыток исчерпан"
	case "paused":
		return "Приостановлено"
	default:
		return "Нет задания обхода страницы"
	}
}

// normalizePageURL is shared by inspection and recrawl requests. The SQL
// gate still checks the exact verified origin independently.
func normalizePageURL(raw string) (string, error) {
	if len(raw) > 1024 || strings.Contains(raw, "#") {
		return "", ErrProof
	}
	normalized, e := registry.Normalize(raw)
	if e != nil || len(normalized) > 1024 {
		return "", ErrProof
	}
	u, e := url.Parse(normalized)
	if e != nil {
		return "", ErrProof
	}
	if _, e = ParseScope(u.Scheme + "://" + u.Host); e != nil {
		return "", ErrProof
	}
	return normalized, nil
}
