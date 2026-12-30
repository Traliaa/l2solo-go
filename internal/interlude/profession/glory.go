package profession

// In Q00220 a letter is exchanged for a glove or contract, then the
// corresponding trophies unlock a scepter. Java tests for the letter first
// and consumes just one glove. A second letter can permanently hide the
// hand-in (Voltar), or let the head count overshoot the exact two (Burai).
type gloryTask struct {
	chief, letter, token, trophy, quota int
	request, reminder                   string
}

var gloryTasks = [...]gloryTask{
	{30615, 3228, 3223, 3221, 1, "30515-02.htm", "30515-04.htm"},
	{30616, 3229, 3225, 3224, 4, "30515-05.htm", "30515-07.htm"},
	{30617, 3231, 3227, 3226, 2, "30501-05.htm", "30501-07.htm"},
	{30619, 3230, 3233, 3234, 30, "30501-02.htm", "30501-04.htm"},
}

// Only edit the transition's copy. Old saves are repaired on the matching
// chief's dialog, in the same transaction as the original quest action.
func (m *machine) gloryReminder() string {
	bag := m.out.Bag
	for _, task := range gloryTasks {
		ready := bag[task.trophy] >= task.quota && task.chief != 30619
		if task.chief == 30615 {
			ready = ready && bag[3222] > 0
		}
		if m.e.Kind == "onEvent" && m.e.Action == task.request && (bag[task.token] > 0 || ready) {
			return task.reminder
		}
		if m.e.Kind != "onTalk" || m.e.NPC != task.chief {
			continue
		}
		if bag[task.token] > 0 || ready {
			delete(bag, task.letter)
		}
		if bag[task.token] > 1 {
			bag[task.token] = 1
		}
		if ready {
			delete(bag, task.token)
			bag[task.trophy] = task.quota
		}
		break
	}
	return ""
}
