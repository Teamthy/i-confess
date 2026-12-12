package seed

import (
	"fmt"
	"strings"
)

// Code in this file is the seed of record for the website's editorial
// content: the journal essays, the FAQ, the "moments" and "packs" rails on
// Explore, and the featured guided sessions. It used to be bundled in the web
// client (web/lib/data.ts); the API now serves it from the site_content table
// (GET /site/catalogue) and EnsureSiteContent installs these rows on boot.
//
// Rows are inserted with ON CONFLICT DO NOTHING: once a row exists, the
// database copy wins, so an editor's change is never undone by a deploy.

// SiteArticle is one journal essay.
type SiteArticle struct {
	Slug        string   `json:"slug"`
	Category    string   `json:"category"`
	Title       string   `json:"title"`
	Excerpt     string   `json:"excerpt"`
	Author      string   `json:"author"`
	Date        string   `json:"date"`
	ReadingTime string   `json:"reading_time"`
	Body        []string `json:"body"`
}

// SiteFAQ is one question on the FAQ page.
type SiteFAQ struct {
	Slug     string `json:"slug"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// SiteRail is a curated set of categories: a "moment" (a time of day or a
// situation), a "mood" (Calm, Focus...) or a "pack" (a premium offline
// mixtape). Icon is a design-system icon key, used by moods.
type SiteRail struct {
	Slug        string   `json:"slug"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Icon        string   `json:"icon,omitempty"`
	Categories  []string `json:"categories"`
}

// SiteSession is a ready guided session: one category at one length. The
// queue itself is assembled from the published library when it plays.
// Featured sessions are the ones listed on the Sessions pages; every
// category has sessions so its "play" button always has one to start.
type SiteSession struct {
	Slug        string `json:"slug"`
	Category    string `json:"category"`
	Minutes     int    `json:"minutes"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Featured    bool   `json:"featured"`
}

// SiteArticles is the journal, newest first.
var SiteArticles = []SiteArticle{
	{
		Slug:        "words-you-repeat",
		Category:    "Reflections",
		Title:       "The words you repeat become the voice you hear",
		Excerpt:     "Why speaking a confession out loud does something silent reading never quite does — and how repetition turns words into belief.",
		Author:      "I CONFESS",
		Date:        "2026-09-01",
		ReadingTime: "4 min read",
		Body: []string{
			"There is a reason every meaningful commitment in history was spoken before it was written. Speech is slower than reading. It costs breath. It passes through the body on the way out, and something about that passage makes the words harder to dismiss.",
			"When you read silently, you can skim past a sentence that convicts you. When you say it — really say it, at speaking volume, alone in a room — the sentence has to survive your own voice. That is a higher bar. It is also the point.",
			"I CONFESS is built around that difference. A confession is written to be spoken: short sentences, present-tense claims, words that stand on Scripture you can check. You hear it in a curated voice, and then you say it yourself. The voice models the rhythm; the repetition makes it yours.",
			"Repetition is not magic. It is maintenance. A sentence you have said thirty times stops being an affirmation and starts being a description — of who you are choosing to be. That is the quiet ambition of the practice: not hype, but orientation.",
			"Start with one minute. One area of life. Say the words out loud where no one can hear you, and notice what it feels like to mean them a little more on the third day than the first.",
		},
	},
	{
		Slug:        "five-minute-practice",
		Category:    "Growth",
		Title:       "A five-minute practice is not a lesser practice",
		Excerpt:     "Short sessions are not a compromise on the way to something more serious. They are the thing itself.",
		Author:      "I CONFESS",
		Date:        "2026-08-18",
		ReadingTime: "3 min read",
		Body: []string{
			"We treat shortness as a defect, as if a practice only counts once it costs an hour. But the practices that actually last are rarely the dramatic ones. They are the ones small enough to survive a bad week.",
			"A five-minute session has a property an hour-long one does not: it fits inside the day you actually had. Not the ideal day — the real one, with the traffic and the interrupted morning and the evening that disappeared.",
			"That is why I CONFESS builds sessions around explicit lengths. Five minutes is a complete experience: a confession, its Scripture, a voice, a moment of stillness at the end. Nothing is withheld to make you upgrade your exhaustion into commitment.",
			"Do the short practice daily and the long one occasionally, and you will get further than the reverse. Consistency is the multiplier. Length is just a setting.",
		},
	},
	{
		Slug:        "words-reviewed-before-published",
		Category:    "Product",
		Title:       "Why every confession is reviewed before you ever see it",
		Excerpt:     "An open library is a trusted library. Inside I CONFESS's editorial and theological review — and why nothing publishes automatically.",
		Author:      "I CONFESS",
		Date:        "2026-08-04",
		ReadingTime: "5 min read",
		Body: []string{
			"Most content platforms optimise for volume. A confession platform cannot. The words are the product, and a wrong or hollow sentence repeated daily does real harm — not dramatically, but by degrees.",
			"So the I CONFESS pipeline is deliberately slow. A confession is drafted, edited, and checked against the Scripture it claims to stand on. Quotations must quote; allusions must allude honestly. A reviewer records the check. Only then does the confession move toward published — and the movement is one-way and enforced, not a habit of the software.",
			"The same gate applies to the community. A confession you write can stay private forever, or you can offer it for review. Nothing publishes automatically — not ever. A person reads it, approves or declines with a reason, and the decision is recorded.",
			"This costs us speed. That is the trade we chose on purpose. You will never open I CONFESS and wonder who checked the words, because the answer is always: we did, before you ever saw them.",
		},
	},
	{
		Slug:        "choose-your-voice",
		Category:    "Mindset",
		Title:       "Choose the voice that helps the words land",
		Excerpt:     "How narration and pacing shape a practice — and why licensed voices are curated rather than generated on demand.",
		Author:      "I CONFESS",
		Date:        "2026-07-21",
		ReadingTime: "3 min read",
		Body: []string{
			"Hearing a sentence and reading it are different events in the body. Hearing it in a steady rhythm can make the words easier to follow and return to.",
			"That is why voice is not an afterthought in I CONFESS. A licensed narration voice is cleared for its intended use and kept consistent; every additional voice must pass its own rights review before it can be listed.",
			"On the web, previews and sessions use your browser's speech engine and a voice available on your device. That is not a studio recording of Grace. Listen to the rhythm, then speak the words yourself and notice what helps them settle.",
		},
	},
	{
		Slug:        "the-quiet-app",
		Category:    "Lifestyle",
		Title:       "Designing a quiet app on purpose",
		Excerpt:     "No badges, no noise, no anxiety mechanics. The design choices behind a product that wants to be part of your morning, not your scrolling.",
		Author:      "I CONFESS",
		Date:        "2026-07-07",
		ReadingTime: "4 min read",
		Body: []string{
			"Most apps compete for attention. I CONFESS competes for a different resource: a few honest minutes. The design reflects that from the first screen — deep calm surfaces, one suggestion, one next step.",
			"We do not use streak guilt. If you miss a morning, the app does not punish you; it simply offers the words again at midday. Missing is part of being human, and the practice is designed to survive it.",
			"Motion is used sparingly, sound is never forced, and nothing autoplays. The loudest thing in I CONFESS should be the words themselves.",
		},
	},
}

// SiteFAQs is the FAQ, in page order.
var SiteFAQs = []SiteFAQ{
	{Slug: "what-is-i-confess", Question: "What is I CONFESS?", Answer: "A digital confession and guided-session platform. You speak confessions — short, Scripture-checked declarations — out loud, hear them in a curated voice, and return to them daily."},
	{Slug: "how-does-i-confess-work", Question: "How does I CONFESS work?", Answer: "Choose a category, pick a length, and the session engine assembles confessions to fit. You hear each one narrated, then say it yourself. That's the whole practice."},
	{Slug: "what-are-categories", Question: "What are categories?", Answer: "The areas of life you confess over — Healing, Peace, Finance, Family, Purpose and 34 more. 39 in total, each with its own reviewed library."},
	{Slug: "can-i-create-my-own-confession", Question: "Can I create my own confession?", Answer: "Yes. Write it, keep it private, or offer it for review. A human reviewer reads every submission before it can become shared or public."},
	{Slug: "can-my-confession-remain-private", Question: "Can my confession remain private?", Answer: "Forever, if you want. Private is the default. Nothing ever publishes automatically."},
	{Slug: "how-does-audio-work", Question: "How does audio work?", Answer: "Grace is the licensed narration voice listed by I CONFESS. On the web, previews and sessions use your browser's speech engine and a voice available on your device; they are not studio recordings of Grace."},
	{Slug: "what-is-premium", Question: "What is Premium?", Answer: "A subscription that adds offline downloads, longer sessions and access to additional licensed voices when they are approved and available. Monthly and annual plans, with a 7-day trial."},
	{Slug: "can-i-use-i-confess-on-the-web", Question: "Can I use I CONFESS on the web?", Answer: "Yes — this site is the full product: explore, listen, build sessions, create confessions and manage your account from the browser."},
	{Slug: "can-i-use-i-confess-on-mobile", Question: "Can I use I CONFESS on mobile?", Answer: "Yes. The iOS and Android app shares your account, favorites, history and routines with the web."},
	{Slug: "how-do-i-manage-my-subscription", Question: "How do I manage my subscription?", Answer: "From Profile → Subscription in the app or web. Upgrade, cancel or restore a purchase any time; store purchases are managed by Apple or Google."},
	{Slug: "how-is-my-data-handled", Question: "How is my data handled?", Answer: "Privately. Your confessions are yours; private content is never reviewed unless you submit it. See the Privacy page for the full account."},
}

// SiteMoments are the "moments" rail on Explore.
var SiteMoments = []SiteRail{
	{Slug: "five-am", Title: "Words for 5am", Description: "Before the day speaks to you.", Categories: []string{"discipline", "purpose", "direction", "confidence"}},
	{Slug: "hard-conversation", Title: "Before a hard conversation", Description: "Slow the tongue, steady the heart.", Categories: []string{"peace", "forgiveness", "love", "wisdom"}},
	{Slug: "bad-news", Title: "After bad news", Description: "Hold the promise while the room is quiet.", Categories: []string{"hope", "peace", "prayer", "emotional-strength"}},
	{Slug: "cant-sleep", Title: "When you cannot sleep", Description: "Set the day down out loud.", Categories: []string{"rest", "peace", "gratitude", "protection"}},
}

// SitePacks are the premium offline mixtapes.
var SitePacks = []SiteRail{
	{Slug: "exam-week", Title: "Exam week pack", Description: "Discipline, direction and rest for the crunch.", Categories: []string{"discipline", "direction", "wisdom", "rest"}},
	{Slug: "new-baby", Title: "New baby pack", Description: "Words for the smallest hours.", Categories: []string{"children", "family", "rest", "provision"}},
	{Slug: "new-job", Title: "New job pack", Description: "Walk in prepared.", Categories: []string{"career", "favor", "confidence", "leadership"}},
}

// SiteMoods are the "moods" tab on Explore in the web app.
var SiteMoods = []SiteRail{
	{Slug: "calm", Title: "Calm", Description: "Find room to breathe.", Icon: "wave", Categories: []string{"peace", "rest", "gratitude"}},
	{Slug: "focus", Title: "Focus", Description: "Choose the next faithful step.", Icon: "compass", Categories: []string{"discipline", "productivity", "direction"}},
	{Slug: "sleep", Title: "Sleep", Description: "Set the day down gently.", Icon: "moon", Categories: []string{"rest", "peace", "prayer"}},
	{Slug: "courage", Title: "Courage", Description: "Meet the hard thing with hope.", Icon: "shield", Categories: []string{"confidence", "overcoming-fear", "breakthrough"}},
}

// SiteCuration is a named list of categories the apps pick from: the
// morning and evening pools behind "Today", the categories suggested to a
// listener who has not chosen any interests yet, and the heavier categories
// whose pages carry a note pointing to a free helpline.
type SiteCuration struct {
	Slug       string   `json:"slug"`
	Categories []string `json:"categories"`
}

// SiteCurations are the curated category lists.
var SiteCurations = []SiteCuration{
	{Slug: "daily-morning", Categories: []string{"confidence", "purpose", "discipline", "favor", "career", "success", "direction", "leadership"}},
	{Slug: "daily-evening", Categories: []string{"peace", "rest", "hope", "forgiveness", "gratitude", "family", "love", "prayer"}},
	{Slug: "starter-interests", Categories: []string{"peace", "healing", "faith", "finance"}},
	{Slug: "care-note", Categories: []string{"overcoming-fear", "emotional-strength", "forgiveness", "hope", "rest"}},
}

// featuredSessionCategories is how many categories, in canonical order,
// have their sessions featured; featuredSessionMinutes are the lengths
// offered for every category.
const featuredSessionCategories = 12

var featuredSessionMinutes = []int{5, 10, 15}

// SiteSessions returns the ready guided sessions: every canonical category
// at five, ten and fifteen minutes, the first twelve categories featured.
func SiteSessions() []SiteSession {
	out := make([]SiteSession, 0, len(CanonicalCategories)*len(featuredSessionMinutes))
	for i, c := range CanonicalCategories {
		for _, m := range featuredSessionMinutes {
			unit := "minutes"
			if m == 1 {
				unit = "minute"
			}
			out = append(out, SiteSession{
				Slug:        fmt.Sprintf("%s-%d-min", c.Slug, m),
				Category:    c.Slug,
				Minutes:     m,
				Title:       fmt.Sprintf("%s — %d %s", c.Name, m, unit),
				Description: fmt.Sprintf("An engine-assembled %d-minute experience over %s.", m, strings.ToLower(c.Name)),
				Featured:    i < featuredSessionCategories,
			})
		}
	}
	return out
}
