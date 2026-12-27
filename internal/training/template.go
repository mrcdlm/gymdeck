package training

// Vorlage für neue Benutzer. Sie wird kopiert und lässt sich danach frei ändern.
type (
	TemplateProgram struct {
		Name string
		Days []TemplateDay
	}
	TemplateDay struct {
		Name      string
		Exercises []TemplateExercise
	}
	TemplateExercise struct {
		Name           string
		Sets, Min, Max int
		Superset       int // gleiche Zahl = gleicher Supersatz, 0 = keiner
		Note           string
		Muscles        []string
	}
)

// TemplateStepG ist die Gewichtsstufe der Vorlage, TemplateRestS die Pause.
const (
	TemplateStepG = 5000
	TemplateRestS = 120
)

var Template = TemplateProgram{Name: "Ganzkörper", Days: []TemplateDay{
	{Name: "Plan A", Exercises: []TemplateExercise{
		{Name: "Beinpresse", Sets: 3, Min: 8, Max: 12, Muscles: []string{"Oberschenkel vorne", "Gesäß"}},
		{Name: "Brustpresse", Sets: 3, Min: 8, Max: 12, Muscles: []string{"Brust"}},
		{Name: "Latzug", Sets: 3, Min: 8, Max: 12, Muscles: []string{"Rücken"}},
		{Name: "Beinbeuger", Sets: 3, Min: 10, Max: 15, Muscles: []string{"Oberschenkel hinten"}},
		{Name: "Schulterpresse", Sets: 2, Min: 8, Max: 12, Muscles: []string{"Schultern"}},
		{Name: "Bauchmaschine/Crunch", Sets: 2, Min: 10, Max: 15, Muscles: []string{"Bauch"}},
	}},
	{Name: "Plan B", Exercises: []TemplateExercise{
		{Name: "Beinpresse Füße tief", Sets: 3, Min: 8, Max: 12, Note: "Alternativ Hackenschmidt", Muscles: []string{"Oberschenkel vorne", "Gesäß"}},
		{Name: "Rudern sitzend", Sets: 3, Min: 8, Max: 12, Muscles: []string{"Rücken"}},
		{Name: "Schrägbankdrücken Maschine", Sets: 3, Min: 8, Max: 12, Muscles: []string{"Brust"}},
		{Name: "Beinstrecker", Sets: 2, Min: 12, Max: 15, Muscles: []string{"Oberschenkel vorne"}},
		{Name: "Rückenstrecker", Sets: 2, Min: 10, Max: 15, Muscles: []string{"unterer Rücken"}},
		{Name: "Bizepsmaschine", Sets: 2, Min: 10, Max: 15, Superset: 1, Muscles: []string{"Bizeps"}},
		{Name: "Trizepsmaschine", Sets: 2, Min: 10, Max: 15, Superset: 1, Muscles: []string{"Trizeps"}},
	}},
}}

// TemplateExtra sind Übungen, die ohne festen Platz im Plan mitkommen.
var TemplateExtra = []TemplateExercise{{Name: "Hackenschmidt", Muscles: []string{"Oberschenkel vorne", "Gesäß"}}}
