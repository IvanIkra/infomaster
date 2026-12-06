package store

import (
	"path/filepath"
	"testing"
)

// D105: the Even Hub plugin's notification queue and the glasses' serial number it kept are dropped on opening.
func TestOpenDropsTheEvenHubQueue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "infomaster.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("create table evenhub_queue (id integer primary key)"); err != nil {
		t.Fatal(err)
	}
	if err := s.PutJSON("evenhub.device", map[string]string{"sn": "SN-FAKE-0001"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutJSON("something.else", map[string]string{"keep": "me"}); err != nil {
		t.Fatal(err)
	}
	s.Close()

	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var tables int
	if err := s.DB.QueryRow("select count(*) from sqlite_master where name = 'evenhub_queue'").Scan(&tables); err != nil || tables != 0 {
		t.Errorf("the queue's table is still there: %d %v", tables, err)
	}
	var left map[string]string
	if found, err := s.GetJSON("evenhub.device", &left); err != nil || found {
		t.Errorf("the serial number is still kept: %v %v", found, err)
	}
	if found, err := s.GetJSON("something.else", &left); err != nil || !found {
		t.Errorf("another key went with it: %v %v", found, err)
	}
}
