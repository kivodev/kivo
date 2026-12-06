package main

import (
	"strings"
	"testing"
)

func TestTrimDropsAdminUnusedAndEnums(t *testing.T) {
	const spec = `openapi: 3.0.3
paths:
  /api/v1/works/{id}:
    get:
      operationId: getWork
      tags: [works]
      x-kivo-access: viewer
      responses:
        '200':
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Work'
  /api/v1/tasks:
    get:
      operationId: listTasks
      tags: [tasks]
      x-kivo-access: admin
      responses:
        '200':
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Task'
components:
  schemas:
    Work:
      type: object
      properties:
        kind:
          $ref: '#/components/schemas/WorkKind'
    WorkKind:
      type: string
      enum: [movie, series]
    Task:
      type: object
    EventMessage:
      type: object
`
	gotBytes, err := trim([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	got := string(gotBytes)
	for _, want := range []string{"getWork", "Work:", "WorkKind:", "EventMessage:"} {
		if !strings.Contains(got, want) {
			t.Errorf("trimmed spec missing %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"listTasks", "Task:", "enum:"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("trimmed spec still contains %q:\n%s", unwanted, got)
		}
	}
}
