package api

import (
	"errors"
	"net/http"
	"strings"

	"portfolio-api/internal/httpx"
	"portfolio-api/internal/model"
	"portfolio-api/internal/store"
)

// connectionInput is the public contact-form payload.
type connectionInput struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Subject string `json:"subject"`
	Message string `json:"message"`
	// Website is a honeypot. Real visitors never see or fill this field (hide it
	// with CSS); bots that fill every input reveal themselves.
	Website string `json:"website"`
}

type connectionReceipt struct {
	ID      int64  `json:"id"`
	Message string `json:"message"`
}

func connectionStoreErr(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return httpx.NotFound("connection")
	}
	return err
}

func (s *Server) createConnection(w http.ResponseWriter, r *http.Request) error {
	var in connectionInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.TrimSpace(in.Email)
	in.Subject = strings.TrimSpace(in.Subject)
	in.Message = strings.TrimSpace(in.Message)

	var v httpx.Validator
	checkLen(&v, "name", in.Name, 1, 100)
	checkEmail(&v, "email", in.Email)
	checkLen(&v, "subject", in.Subject, 0, 150)
	checkLen(&v, "message", in.Message, 10, 5000)
	if err := v.Err(); err != nil {
		return err
	}

	receipt := connectionReceipt{Message: "Thanks for reaching out! I'll get back to you soon."}

	// Honeypot tripped: pretend success so the bot learns nothing, store nothing.
	if strings.TrimSpace(in.Website) != "" {
		return httpx.JSON(w, http.StatusCreated, receipt)
	}

	created, err := s.store.CreateConnection(r.Context(), &model.Connection{
		Name:      in.Name,
		Email:     in.Email,
		Subject:   in.Subject,
		Message:   in.Message,
		IPHash:    s.hashIP(httpx.ClientIP(r.Context())),
		UserAgent: truncate(r.UserAgent(), 200),
	})
	if err != nil {
		return err
	}
	s.notifier.NewConnection(*created)

	receipt.ID = created.ID
	return httpx.JSON(w, http.StatusCreated, receipt)
}

func (s *Server) listConnections(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r, 50, 100)
	if err != nil {
		return err
	}
	f := store.ConnectionFilter{Limit: page.Limit, Offset: page.Offset}
	if st := r.URL.Query().Get("status"); st != "" {
		if !model.ConnectionStatus(st).Valid() {
			return httpx.Validation([]httpx.FieldError{{Field: "status", Message: "unknown status"}})
		}
		f.Status = model.ConnectionStatus(st)
	}
	items, total, err := s.store.ListConnections(r.Context(), f)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, httpx.List[model.Connection]{
		Data: items, Meta: httpx.Meta{Total: total, Limit: page.Limit, Offset: page.Offset},
	})
}

func (s *Server) getConnection(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "connection")
	if err != nil {
		return err
	}
	c, err := s.store.GetConnection(r.Context(), id)
	if err != nil {
		return connectionStoreErr(err)
	}
	return httpx.JSON(w, http.StatusOK, c)
}

func (s *Server) updateConnection(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "connection")
	if err != nil {
		return err
	}
	var in struct {
		Status model.ConnectionStatus `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	if !in.Status.Valid() {
		return httpx.Validation([]httpx.FieldError{{
			Field: "status", Message: "must be one of: new, read, replied, archived, spam"}})
	}
	c, err := s.store.UpdateConnectionStatus(r.Context(), id, in.Status)
	if err != nil {
		return connectionStoreErr(err)
	}
	return httpx.JSON(w, http.StatusOK, c)
}

func (s *Server) deleteConnection(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "connection")
	if err != nil {
		return err
	}
	if err := s.store.DeleteConnection(r.Context(), id); err != nil {
		return connectionStoreErr(err)
	}
	return httpx.NoContent(w)
}
