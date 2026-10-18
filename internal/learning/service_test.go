package learning

import (
	"github.com/hashemiw/BazarakBackend/internal/models"
	"testing"
)

func TestGrade(t *testing.T) {
	qs := []models.Question{{ID: 1, Options: []string{"a", "b"}, CorrectIndex: 0}, {ID: 2, Options: []string{"a", "b"}, CorrectIndex: 1}}
	score, passed, _, err := Grade(qs, []models.Answer{{QuestionID: 1, Option: 0}, {QuestionID: 2, Option: 0}}, 80)
	if err != nil || score != 50 || passed {
		t.Fatal(score, passed, err)
	}
	for _, a := range [][]models.Answer{nil, {{QuestionID: 1, Option: 0}}, {{QuestionID: 1, Option: 0}, {QuestionID: 1, Option: 0}}, {{QuestionID: 1, Option: -1}, {QuestionID: 2, Option: 1}}, {{QuestionID: 99, Option: 0}, {QuestionID: 2, Option: 1}}} {
		if _, _, _, err := Grade(qs, a, 80); err == nil {
			t.Fatal("invalid submission accepted")
		}
	}
	score, passed, _, err = Grade(qs, []models.Answer{{QuestionID: 2, Option: 1}, {QuestionID: 1, Option: 0}}, 80)
	if err != nil || score != 100 || !passed {
		t.Fatal(score, passed, err)
	}
}
