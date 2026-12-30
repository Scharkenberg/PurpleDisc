package xscript

import "testing"

// The pairs that decide the classes: each must match both ways (every word of one's key begins a
// word of the other's).
var same = [][2]string{
	{"ido malka", "עידו מלכה"}, {"omer adam", "עומר אדם"}, {"eyal golan", "אייל גולן"},
	{"zemfira", "Земфира"}, {"viktor tsoi", "Виктор Цой"}, {"kino", "Кино"},
	{"irini papa", "Ειρήνη Παππά"}, {"fairuz", "فيروز"}, {"amr diab", "عمرو دياب"},
	{"nancy ajram", "نانسي عجرم"},
	// Hebrew
	{"noa kirel", "נועה קירל"}, {"shlomo artzi", "שלמה ארצי"}, {"arik einstein", "אריק איינשטיין"},
	{"idan raichel", "עידן רייכל"}, {"eden ben zaken", "עדן בן זקן"}, {"netta", "נטע"},
	{"yehoram gaon", "יהורם גאון"}, {"zohar argov", "זוהר ארגוב"}, {"moshe peretz", "משה פרץ"},
	{"ishay ribo", "ישי ריבו"},
	// Cyrillic
	{"alla pugacheva", "Алла Пугачёва"}, {"vladimir vysotsky", "Владимир Высоцкий"},
	{"leningrad", "Ленинград"}, {"splin", "Сплин"}, {"mumiy troll", "Мумий Тролль"},
	{"dima bilan", "Дима Билан"}, {"monetochka", "Монеточка"}, {"akvarium", "Аквариум"},
	{"nautilus pompilius", "Наутилус Помпилиус"}, {"ruki vverkh", "Руки Вверх"},
	// Greek
	{"anna vissi", "Άννα Βίσση"}, {"sakis rouvas", "Σάκης Ρουβάς"}, {"eleni foureira", "Ελένη Φουρέιρα"},
	{"marinella", "Μαρινέλλα"}, {"mikis theodorakis", "Μίκης Θεοδωράκης"}, {"nikos vertis", "Νίκος Βέρτης"},
	{"despina vandi", "Δέσποινα Βανδή"}, {"helena paparizou", "Έλενα Παπαρίζου"},
	{"melina merkouri", "Μελίνα Μερκούρη"}, {"nana mouskouri", "Νάνα Μούσχουρη"},
	// Arabic
	{"umm kulthum", "أم كلثوم"}, {"tamer hosny", "تامر حسني"}, {"elissa", "إليسا"},
	{"haifa wehbe", "هيفاء وهبي"}, {"mohamed mounir", "محمد منير"}, {"ragheb alama", "راغب علامة"},
	{"sherine", "شيرين"}, {"latifa", "لطيفة"}, {"assala", "أصالة"}, {"angham", "أنغام"},
	{"wael kfoury", "وائل كفوري"}, {"najwa karam", "نجوى كرم"},
	// Letters with two readings, Greek digraphs, tch
	{"david broza", "דוד ברוזה"}, {"levi", "לוי"}, {"haim moshe", "חיים משה"}, {"hanan ben ari", "חנן בן ארי"},
	{"michal", "מיכל"}, {"sarit hadad", "שרית חדד"}, {"zvika pick", "צביקה פיק"}, {"vered", "ורד"},
	{"giorgos dalaras", "Γιώργος Νταλάρας"}, {"bouzouki", "μπουζούκι"}, {"tchaikovsky", "Чайковский"},
}

// A query that must not find a row (one way: the query, then the row).
var notFound = [][2]string{{"mama", "מלך"}, {"dado", "דג"}, {"levi", "לב"}, {"ido", "דבש"}}

// Pairs that must not match.
var differ = [][2]string{
	{"ido malka", "Земфира"}, {"omer adam", "Виктор Цой"}, {"kino", "עומר אדם"},
	{"fairuz", "Ειρήνη Παππά"}, {"amr diab", "נועה קירל"}, {"zemfira", "عمرو دياب"},
	{"eyal golan", "Алла Пугачёва"}, {"nancy ajram", "שלמה ארצי"}, {"anna vissi", "تامر حسني"},
	{"sakis rouvas", "Монеточка"},
}

func TestKeyPairs(t *testing.T) {
	for _, p := range same {
		a, b := Key(p[0]), Key(p[1])
		if !MatchKeys(a, b) || !MatchKeys(b, a) {
			t.Errorf("%q (%q) and %q (%q) do not meet", p[0], a, p[1], b)
		}
	}
	for _, p := range notFound {
		if a, b := Key(p[0]), Key(p[1]); MatchKeys(a, b) {
			t.Errorf("%q (%q) finds %q (%q)", p[0], a, p[1], b)
		}
	}
	for _, p := range differ {
		a, b := Key(p[0]), Key(p[1])
		if MatchKeys(a, b) || MatchKeys(b, a) {
			t.Errorf("%q (%q) and %q (%q) meet", p[0], a, p[1], b)
		}
	}
}

// One spelling per script, the commonest reading.
func TestGuess(t *testing.T) {
	for _, c := range []struct {
		q    string
		to   Script
		want string
	}{
		{"ido malka", Hebrew, "אידו מלקה"},
		{"zemfira", Cyrillic, "земфира"},
		{"amr diab", Arabic, "امر دياب"},
		{"irini papa", Greek, "ιρινι παπα"},
		{"עידו מלכה", Latin, "ido mlka"},
		{"Земфира", Latin, "zemfira"},
	} {
		if got := Guess(c.q, c.to); got != c.want {
			t.Errorf("Guess(%q, %d) = %q, want %q", c.q, c.to, got, c.want)
		}
	}

	if Guess("abc", Latin) != "" || Of("Земфира") != Cyrillic || Of("123") != None {
		t.Error("scripts")
	}
}
