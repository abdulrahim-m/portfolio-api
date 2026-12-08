// Package seed fills an empty database with realistic sample content so the
// API (and the terminal card) have something to show on first run.
package seed

import (
	"context"

	"portfolio-api/internal/model"
	"portfolio-api/internal/store"
)

func ptr[T any](v T) *T { return &v }

// Run inserts the sample data only when there are no projects yet.
// It reports whether anything was inserted.
func Run(ctx context.Context, st *store.Store) (bool, error) {
	_, total, err := st.ListProjects(ctx, store.ProjectFilter{IncludeHidden: true, Limit: 1})
	if err != nil {
		return false, err
	}
	if total > 0 {
		return false, nil
	}

	if _, err := st.UpdateProfile(ctx, &model.Profile{
		Name:             "Your Name",
		Headline:         "Software engineer who ships small, sturdy things",
		Bio:              "I build backends, tools and the occasional beautiful interface. Replace this with your own story via PUT /api/v1/profile.",
		Location:         "Somewhere on Earth",
		Email:            "hello@example.com",
		AvailableForWork: true,
		Socials: []model.Social{
			{Label: "GitHub", URL: "https://github.com/your-username"},
			{Label: "LinkedIn", URL: "https://www.linkedin.com/in/your-username"},
		},
	}); err != nil {
		return false, err
	}

	projects := []model.Project{
		{
			Slug: "portfolio-api", Name: "Portfolio API", Summary: "The backend behind this site",
			Role: "Designer and sole developer", Status: model.StatusDeployed,
			Architecture: []string{"Go", "SQLite", "OpenAPI"}, License: "MIT", IsPublic: true,
			CodeURL: "https://github.com/your-username/portfolio-api", LiveURL: "https://example.com",
			Overview: "A small, dependency-light Go service that serves projects, a contact form and a profile. Ships with OpenAPI docs and a terminal business card.",
			Featured: true, Visible: true, SortOrder: 1, StartedAt: ptr("2026-01-15"),
		},
		{
			Slug: "habit-garden", Name: "Habit Garden", Summary: "Grow a virtual garden by keeping real habits",
			Role: "Lead developer", Status: model.StatusInDevelopment,
			Architecture: []string{"Kotlin", "Jetpack Compose", "Room"}, License: "Proprietary", IsPublic: false,
			Overview: "An Android app that turns streaks into plants. Currently in closed testing.",
			Featured: true, Visible: true, SortOrder: 2, StartedAt: ptr("2026-06-01"),
		},
		{
			Slug: "tiny-tracer", Name: "Tiny Tracer", Summary: "A friendly CLI for tracing HTTP requests",
			Role: "Author and maintainer", Status: model.StatusBeta,
			Architecture: []string{"Rust", "tokio"}, License: "Apache-2.0", IsPublic: true,
			CodeURL:  "https://github.com/your-username/tiny-tracer",
			Overview: "Prints a timing waterfall for any URL: DNS, TLS, first byte and total.",
			Visible:  true, SortOrder: 3, StartedAt: ptr("2025-09-10"),
		},
		{
			Slug: "retro-notes", Name: "Retro Notes", Summary: "Sticky-note boards for team retrospectives",
			Role: "Full-stack developer", Status: model.StatusArchived,
			Architecture: []string{"TypeScript", "React", "PostgreSQL"}, License: "MIT", IsPublic: true,
			CodeURL:  "https://github.com/your-username/retro-notes",
			Overview: "My first real-time collaborative app. Retired, but still a good reference.",
			Visible:  true, SortOrder: 4, StartedAt: ptr("2023-03-01"),
		},
		{
			Slug: "secret-side-project", Name: "Secret Side Project", Summary: "Not ready for the world yet",
			Role: "Everything", Status: model.StatusPlanned,
			Architecture: []string{"Go"}, License: "", IsPublic: false,
			Overview: "A draft. Only visible with an admin token, to show how `visible: false` works.",
			Visible:  false, SortOrder: 99,
		},
	}
	for i := range projects {
		if _, err := st.CreateProject(ctx, &projects[i]); err != nil {
			return false, err
		}
	}

	experience := []model.Experience{
		{Kind: model.KindWork, Organization: "Example Corp", Title: "Senior Backend Engineer", Location: "Remote",
			StartDate: "2024-02-01", Description: "Own the payments platform: Go services, Postgres and on-call."},
		{Kind: model.KindWork, Organization: "Startup Ltd", Title: "Software Engineer", Location: "Remote",
			StartDate: "2021-06-01", EndDate: ptr("2024-01-31"), Description: "Built the first version of the public API."},
		{Kind: model.KindEducation, Organization: "Your University", Title: "BSc Computer Science",
			StartDate: "2017-09-01", EndDate: ptr("2021-06-30")},
	}
	for i := range experience {
		if _, err := st.CreateExperience(ctx, &experience[i]); err != nil {
			return false, err
		}
	}

	skills := []model.Skill{
		{Name: "Go", Category: "Languages", Level: 5, SortOrder: 1},
		{Name: "TypeScript", Category: "Languages", Level: 4, SortOrder: 2},
		{Name: "Rust", Category: "Languages", Level: 3, SortOrder: 3},
		{Name: "PostgreSQL", Category: "Data", Level: 4, SortOrder: 1},
		{Name: "SQLite", Category: "Data", Level: 4, SortOrder: 2},
		{Name: "Docker", Category: "Tooling", Level: 4, SortOrder: 1},
	}
	for i := range skills {
		if _, err := st.CreateSkill(ctx, &skills[i]); err != nil {
			return false, err
		}
	}
	return true, nil
}
