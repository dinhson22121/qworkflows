package application

import "testing"

func TestReadingProgressTracksPercentAndPublishesChanges(t *testing.T) {
	pub := &fakePublisher{}
	progress := NewReadingProgress(pub)

	if st := progress.Status(); st.Active || st.Percent != 100 {
		t.Fatalf("initial status = %+v, want inactive/100", st)
	}

	progress.Begin(1000)
	if st := progress.Status(); !st.Active || st.Percent != 0 {
		t.Fatalf("after Begin status = %+v, want active/0", st)
	}

	progress.Advance(450)
	if st := progress.Status(); !st.Active || st.Percent != 45 {
		t.Fatalf("after Advance(450) status = %+v, want active/45", st)
	}

	progress.Advance(600)
	if st := progress.Status(); !st.Active || st.Percent != 99 {
		t.Fatalf("after Advance(600) status = %+v, want active/99", st)
	}

	progress.Finish()
	if st := progress.Status(); st.Active || st.Percent != 100 {
		t.Fatalf("after Finish status = %+v, want inactive/100", st)
	}
	if len(pub.events) < 4 {
		t.Fatalf("expected at least 4 reading_progress events, got %d", len(pub.events))
	}
	last := pub.events[len(pub.events)-1]
	if last.Kind != EventReadingProgress || last.Reading == nil || last.Reading.Active {
		t.Fatalf("last event = %+v, want inactive reading_progress", last)
	}
}
