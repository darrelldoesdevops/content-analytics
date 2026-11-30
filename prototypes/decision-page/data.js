// PROTOTYPE data, real numbers extracted 2026-11-30 from youtube-research. Not kept.
window.DATA = {
 "asOf": "2026-11-30",
 "checkout": {
  "goal": 1000,
  "since": "2026-11-23",
  "daily": [
   {
    "date": "2026-11-23",
    "visits": 30
   },
   {
    "date": "2026-11-24",
    "visits": 12
   },
   {
    "date": "2026-11-25",
    "visits": 10
   },
   {
    "date": "2026-11-26",
    "visits": 2
   },
   {
    "date": "2026-11-27",
    "visits": 8
   }
  ],
  "floorPerDay": 50,
  "windowTotal": {
   "from": "2026-11-23",
   "to": "2026-11-28",
   "visits": 64,
   "todayPartial": true,
   "source": "context/analytics-data/2026-11-28/checkout-goal.json"
  },
  "source": "context/analytics-data/2026-11-28/checkout-card-correlation/raw/2026-11-DD-calendar-requestPath.json (Vercel Web Analytics API, root page /, calendar day America/Los_Angeles, visitors)"
 },
 "batches": [
  {
   "id": "standin",
   "name": "STAND-IN: clip queue Nov 15\u201323",
   "publishedFrom": "2026-11-15",
   "publishedTo": "2026-11-23",
   "pieceIds": [
    "s02-80k-family-san-diego",
    "s18-ai-ending-cloud-engineering",
    "s03-daughters-first-vm",
    "s01-tie-answers-to-projects",
    "s07-failed-aws-cert",
    "m03s-no-it-background",
    "s19-briefs-without-steps",
    "s15-1300-chats-four-offers",
    "m02s-ai-flooded-hiring"
   ],
   "strategy": "Not a real Batch. Real numbers from the Nov 15\u201323 clips, grouped so the layouts have something to show while sc01 has no reads yet."
  },
  {
   "id": "sc01",
   "name": "Sandcastles ideas, round 1",
   "publishedFrom": "2026-11-28",
   "publishedTo": "2026-12-04",
   "pieceIds": [
    "d1-get-into-devops-again",
    "d2-containers-not-tiny-linux",
    "d3-first-three-projects",
    "d4-where-the-bottleneck-went",
    "d5-what-ops-people-know",
    "d6-learning-faster-wrong-direction",
    "d7-resume-bullet-home-project"
   ],
   "strategy": "Seven purpose-made Shorts that send people to the 9 project plans (4 narrow, 2 broad, 1 wildcard; pitch and no-pitch alternate), one a day at 17:00 PT on TikTok, YouTube and Instagram, beside the clip queue, until 1,000 checkout visits"
  },
  {
   "id": "sc02",
   "name": "6x5 grid",
   "publishedFrom": null,
   "publishedTo": null,
   "pieceIds": [],
   "strategy": "6 topics x 5 formats = 30 days of content (Kallaway), filled from watchlist data and Darrell's sc01 notes; a list idea ships as both an on-screen list video and a carousel"
  }
 ],
 "pieces": [
  {
   "id": "d7-resume-bullet-home-project",
   "title": "3 Questions Every DevOps Resume Bullet Should Answer",
   "batch": "sc01",
   "labels": {
    "job": null,
    "topic": null,
    "format": "a_vs_b_comparison",
    "look": "comparison_clone",
    "opening": "This is a resume bullet for a home project. This is a better one. What's the difference?",
    "cta": "pitch"
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7713067508697156878",
     "published": "2026-12-04T17:00:00-08:00",
     "lengthS": 89.0,
     "obs": {},
     "latest": null
    },
    {
     "platform": "youtube",
     "url": "https://youtube.com/shorts/OfpkrFUsaBU",
     "published": "2026-12-04T17:00:00-08:00",
     "lengthS": 89.0,
     "obs": {},
     "latest": null
    },
    {
     "platform": "instagram",
     "url": null,
     "published": "2026-12-04T17:00:00-08:00",
     "lengthS": 89.0,
     "obs": {},
     "latest": null
    }
   ],
   "packaging": null,
   "day": "D7",
   "role": "narrow",
   "forecast": {
    "reach": {
     "tiktok": "Top pick",
     "youtube": "Exploratory",
     "instagram": "Leading"
    },
    "offer": "Next pick"
   }
  },
  {
   "id": "d6-learning-faster-wrong-direction",
   "title": "How to Keep AI From Taking You Down a Rabbit Hole",
   "batch": "sc01",
   "labels": {
    "job": null,
    "topic": null,
    "format": "breakdown_explainer",
    "look": "full_screen_hybrid",
    "opening": "The faster AI teaches you, the easier it is to learn the wrong thing first.",
    "cta": "no pitch"
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7713065022338960653",
     "published": "2026-12-03T17:00:00-08:00",
     "lengthS": 118.1,
     "obs": {},
     "latest": null
    },
    {
     "platform": "youtube",
     "url": "https://youtube.com/shorts/HL1sGqvHwVE",
     "published": "2026-12-03T17:00:00-08:00",
     "lengthS": 118.1,
     "obs": {},
     "latest": null
    },
    {
     "platform": "instagram",
     "url": null,
     "published": "2026-12-03T17:00:00-08:00",
     "lengthS": 118.1,
     "obs": {},
     "latest": null
    }
   ],
   "packaging": null,
   "day": "D6",
   "role": "wildcard",
   "forecast": {
    "reach": {
     "tiktok": "Exploratory",
     "youtube": "Top pick",
     "instagram": "Exploratory"
    },
    "offer": "Lower direct"
   }
  },
  {
   "id": "d5-what-ops-people-know",
   "title": "Coming From Ops? Your DevOps Gap Is the Automation",
   "batch": "sc01",
   "labels": {
    "job": null,
    "topic": null,
    "format": "breakdown_explainer",
    "look": "office_room_yap",
    "opening": "Stop believing that developers have a head start getting into DevOps. You've got the half that's harder to learn.",
    "cta": "pitch"
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7713066929413426445",
     "published": "2026-12-02T17:00:00-08:00",
     "lengthS": 118.2,
     "obs": {},
     "latest": null
    },
    {
     "platform": "youtube",
     "url": "https://youtube.com/shorts/bL2z59g1WmM",
     "published": "2026-12-02T17:00:00-08:00",
     "lengthS": 118.2,
     "obs": {},
     "latest": null
    },
    {
     "platform": "instagram",
     "url": null,
     "published": "2026-12-02T17:00:00-08:00",
     "lengthS": 118.2,
     "obs": {},
     "latest": null
    }
   ],
   "packaging": null,
   "day": "D5",
   "role": "narrow",
   "forecast": {
    "reach": {
     "tiktok": "Middle",
     "youtube": "Middle",
     "instagram": "Middle"
    },
    "offer": "Next pick"
   }
  },
  {
   "id": "d4-where-the-bottleneck-went",
   "title": "Why AI Moved the Bottleneck to DevOps Engineers",
   "batch": "sc01",
   "labels": {
    "job": null,
    "topic": null,
    "format": "breakdown_explainer",
    "look": "office_room_yap",
    "opening": "AI is making DevOps engineers more valuable.",
    "cta": "no pitch"
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7713063491929771295",
     "published": "2026-12-01T17:00:00-08:00",
     "lengthS": 98.3,
     "obs": {},
     "latest": null
    },
    {
     "platform": "youtube",
     "url": "https://youtube.com/shorts/EDjSQXEqzKA",
     "published": "2026-12-01T17:00:00-08:00",
     "lengthS": 98.3,
     "obs": {},
     "latest": null
    },
    {
     "platform": "instagram",
     "url": null,
     "published": "2026-12-01T17:00:00-08:00",
     "lengthS": 98.3,
     "obs": {},
     "latest": null
    }
   ],
   "packaging": null,
   "day": "D4",
   "role": "broad",
   "forecast": {
    "reach": {
     "tiktok": "Middle",
     "youtube": "Leading",
     "instagram": "Middle"
    },
    "offer": "Lower direct"
   }
  },
  {
   "id": "d3-first-three-projects",
   "title": "Deploy by Hand Before You Build a CI/CD Pipeline",
   "batch": "sc01",
   "labels": {
    "job": null,
    "topic": null,
    "format": "listicle",
    "look": "office_room_yap",
    "opening": "If you're a sysadmin and you don't know where to start with DevOps, here are the three projects I'd do first.",
    "cta": "pitch"
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7713062734689996045",
     "published": "2026-11-30T17:00:00-08:00",
     "lengthS": 115.4,
     "obs": {},
     "latest": null
    },
    {
     "platform": "youtube",
     "url": "https://youtube.com/shorts/omG0kesuD6w",
     "published": "2026-11-30T17:00:00-08:00",
     "lengthS": 115.4,
     "obs": {},
     "latest": null
    },
    {
     "platform": "instagram",
     "url": null,
     "published": "2026-11-30T17:00:00-08:00",
     "lengthS": 115.4,
     "obs": {},
     "latest": null
    }
   ],
   "packaging": null,
   "day": "D3",
   "role": "narrow",
   "forecast": {
    "reach": {
     "tiktok": "Middle",
     "youtube": "Middle",
     "instagram": "Middle"
    },
    "offer": "Leading"
   }
  },
  {
   "id": "d2-containers-not-tiny-linux",
   "title": "How to Explain Containers vs VMs in an Interview",
   "batch": "sc01",
   "labels": {
    "job": null,
    "topic": null,
    "format": "breakdown_explainer",
    "look": "faceless_reaction_explainer",
    "opening": "Most people don't realize a Docker container's just a program. So why does it look like its own computer?",
    "cta": "no pitch"
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7713066407822396686",
     "published": "2026-11-29T17:00:00-08:00",
     "lengthS": 131.6,
     "obs": {},
     "latest": null
    },
    {
     "platform": "youtube",
     "url": "https://youtube.com/shorts/4W0Jd7XDxpQ",
     "published": "2026-11-29T17:00:00-08:00",
     "lengthS": 131.6,
     "obs": {},
     "latest": null
    },
    {
     "platform": "instagram",
     "url": null,
     "published": "2026-11-29T17:00:00-08:00",
     "lengthS": 131.6,
     "obs": {},
     "latest": null
    }
   ],
   "packaging": null,
   "day": "D2",
   "role": "broad",
   "forecast": {
    "reach": {
     "tiktok": "Leading",
     "youtube": "Top pick",
     "instagram": "Top pick"
    },
    "offer": "Lower direct"
   }
  },
  {
   "id": "d1-get-into-devops-again",
   "title": "Help Desk to DevOps? Build One Project, Then Repeat",
   "batch": "sc01",
   "labels": {
    "job": null,
    "topic": null,
    "format": "breakdown_explainer",
    "look": "office_room_yap",
    "opening": "This is the DevOps advice I wish I'd had back when I was on the help desk.",
    "cta": "pitch"
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7713061083728071949",
     "published": "2026-11-28T17:00:00-08:00",
     "lengthS": 94.9,
     "obs": {},
     "latest": null
    },
    {
     "platform": "youtube",
     "url": "https://youtube.com/shorts/g-DmoRBf0Yw",
     "published": "2026-11-28T17:00:00-08:00",
     "lengthS": 94.9,
     "obs": {},
     "latest": null
    },
    {
     "platform": "instagram",
     "url": null,
     "published": "2026-11-28T17:00:00-08:00",
     "lengthS": 94.9,
     "obs": {},
     "latest": null
    }
   ],
   "packaging": null,
   "day": "D1",
   "role": "narrow",
   "forecast": {
    "reach": {
     "tiktok": "Top pick",
     "youtube": "Middle",
     "instagram": "Top pick"
    },
    "offer": "Leading"
   }
  },
  {
   "id": "r3-finish-all-9-projects",
   "title": "r3-finish-all-9-projects",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://youtube.com/shorts/JZwdHbVbLJ4",
     "published": "2026-11-29T08:00:00-08:00",
     "lengthS": null,
     "obs": {},
     "latest": null
    },
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7707163868031765773",
     "published": "2026-11-29T08:00:00-08:00",
     "lengthS": null,
     "obs": {},
     "latest": null
    }
   ],
   "packaging": null
  },
  {
   "id": "s16-learn-how-to-learn",
   "title": "s16-learn-how-to-learn",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://youtube.com/shorts/cj0D1nbPH9I",
     "published": "2026-11-28T08:00:00-08:00",
     "lengthS": null,
     "obs": {},
     "latest": null
    },
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7707164061724577038",
     "published": "2026-11-28T08:00:00-08:00",
     "lengthS": null,
     "obs": {},
     "latest": null
    }
   ],
   "packaging": null
  },
  {
   "id": "s13-three-rules-for-a-project",
   "title": "s13-three-rules-for-a-project",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://youtube.com/shorts/_a26x_UNH9Q",
     "published": "2026-11-30T08:00:00-08:00",
     "lengthS": null,
     "obs": {},
     "latest": null
    },
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7710533458094722318",
     "published": "2026-11-30T08:00:00-08:00",
     "lengthS": null,
     "obs": {},
     "latest": null
    }
   ],
   "packaging": null
  },
  {
   "id": "s04-keep-sample-app-simple",
   "title": "Your DevOps Project Doesn't Need a Real Business App",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7707163322747030798",
     "published": "2026-11-27T08:00:00-08:00",
     "lengthS": 69,
     "obs": {},
     "latest": {
      "views": 391,
      "likes": 19,
      "comments": 0,
      "readAgeH": 12.0
     }
    },
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=sSRBMydvB80",
     "published": "2026-11-27T08:00:00-08:00",
     "lengthS": 70,
     "obs": {
      "24h": {
       "views": 11,
       "readAgeH": 24
      }
     },
     "latest": {
      "views": 9,
      "comments": 0,
      "readAgeH": 12.0
     }
    }
   ],
   "packaging": {
    "impressions": 1,
    "ctr": 0.0,
    "avdS": null,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "r1-ai-cant-learn-for-you",
   "title": "How I'd Prompt ChatGPT With a DevOps Project Plan",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7707162815739596046",
     "published": "2026-11-26T08:00:00-08:00",
     "lengthS": 56,
     "obs": {
      "24h": {
       "views": 504,
       "readAgeH": 36.0
      }
     },
     "latest": {
      "views": 504,
      "likes": 28,
      "comments": 3,
      "readAgeH": 36.0
     }
    },
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=LOr6dmIuhgo",
     "published": "2026-11-26T08:00:00-08:00",
     "lengthS": 57,
     "obs": {
      "24h": {
       "views": 39,
       "readAgeH": 24
      }
     },
     "latest": {
      "views": 45,
      "comments": 0,
      "readAgeH": 36.0
     }
    }
   ],
   "packaging": {
    "impressions": 144,
    "ctr": 0.0347,
    "avdS": 18.4,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "s11-forgetting-infra-fundamentals",
   "title": "You Don't Have to Memorize Infrastructure Basics",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7707163617325583630",
     "published": "2026-11-25T08:00:00-08:00",
     "lengthS": 86,
     "obs": {
      "24h": {
       "views": 502,
       "readAgeH": 60.0
      }
     },
     "latest": {
      "views": 502,
      "likes": 29,
      "comments": 1,
      "readAgeH": 60.0
     }
    },
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=XDz8y_UWEPk",
     "published": "2026-11-25T08:00:00-08:00",
     "lengthS": 87,
     "obs": {
      "24h": {
       "views": 8,
       "readAgeH": 24
      }
     },
     "latest": {
      "views": 14,
      "comments": 0,
      "readAgeH": 60.0
     }
    }
   ],
   "packaging": {
    "impressions": 43,
    "ctr": 0.0,
    "avdS": 13.6,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "s14-personal-projects-first-job",
   "title": "List Your Personal Projects as Independent Study",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7707162028019830046",
     "published": "2026-11-24T08:00:00-08:00",
     "lengthS": 71,
     "obs": {
      "24h": {
       "views": 431,
       "readAgeH": 84.0
      }
     },
     "latest": {
      "views": 431,
      "likes": 36,
      "comments": 1,
      "readAgeH": 84.0
     }
    },
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=a1Ifs3Cz8s8",
     "published": "2026-11-24T08:00:00-08:00",
     "lengthS": 72,
     "obs": {
      "24h": {
       "views": 108,
       "readAgeH": 24
      }
     },
     "latest": {
      "views": 116,
      "comments": 0,
      "readAgeH": 84.0
     }
    }
   ],
   "packaging": {
    "impressions": 153,
    "ctr": 0.02,
    "avdS": 22.0,
    "homeImpressions": 11,
    "format": "short",
    "window": "impressions/ctr/home: Oct 31-Nov 27 (youtube-ctr-by-format.json); avdS: watch hours/views Oct 30-Nov 26 (youtube-content-28d-sheet1.csv)"
   }
  },
  {
   "id": "m03-16x9-no-it-background",
   "title": "Breaking Into DevOps With No IT Background in 2027",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=LUxuFNLl1oE",
     "published": "2026-11-24T08:00:00-08:00",
     "lengthS": 188,
     "kind": "video",
     "obs": {
      "24h": {
       "views": 28,
       "readAgeH": 24
      }
     },
     "latest": {
      "views": 39,
      "comments": 0,
      "readAgeH": 84.0
     }
    }
   ],
   "packaging": {
    "impressions": 900,
    "ctr": 0.011,
    "avdS": 61.2,
    "homeImpressions": 79,
    "format": "mid",
    "window": "impressions/ctr/home: Oct 31-Nov 27 (youtube-ctr-by-format.json); avdS: watch hours/views Oct 30-Nov 26 (youtube-content-28d-sheet1.csv)"
   }
  },
  {
   "id": "m02s-ai-flooded-hiring",
   "title": "Is AI Making Cloud Support Jobs Harder to Get?",
   "batch": "standin",
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7707162096642952461",
     "published": "2026-11-23T08:00:00-08:00",
     "lengthS": 174,
     "obs": {
      "24h": {
       "views": 688,
       "readAgeH": 108.0
      }
     },
     "latest": {
      "views": 688,
      "likes": 42,
      "comments": 2,
      "readAgeH": 108.0
     }
    },
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=IpNUpqvkEL0",
     "published": "2026-11-23T08:00:00-08:00",
     "lengthS": 175,
     "obs": {
      "24h": {
       "views": 140,
       "readAgeH": 108.0
      }
     },
     "latest": {
      "views": 140,
      "comments": 0,
      "readAgeH": 108.0
     }
    }
   ],
   "packaging": {
    "impressions": 358,
    "ctr": 0.022,
    "avdS": 47.8,
    "homeImpressions": 11,
    "format": "short",
    "window": "impressions/ctr/home: Oct 31-Nov 27 (youtube-ctr-by-format.json); avdS: watch hours/views Oct 30-Nov 26 (youtube-content-28d-sheet1.csv)"
   }
  },
  {
   "id": "s15-1300-chats-four-offers",
   "title": "1,300 Recruiter Chats, 70 Interviews, 4 Offers",
   "batch": "standin",
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7707160914570579214",
     "published": "2026-11-22T08:00:00-08:00",
     "lengthS": 95,
     "obs": {
      "24h": {
       "views": 609,
       "readAgeH": 132.0
      }
     },
     "latest": {
      "views": 609,
      "likes": 47,
      "comments": 1,
      "readAgeH": 132.0
     }
    },
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=NAx7TLQZEhc",
     "published": "2026-11-22T08:00:00-08:00",
     "lengthS": 96,
     "obs": {
      "24h": {
       "views": 5,
       "readAgeH": 24
      }
     },
     "latest": {
      "views": 13,
      "comments": 0,
      "readAgeH": 132.0
     }
    }
   ],
   "packaging": {
    "impressions": 52,
    "ctr": 0.0,
    "avdS": 18.2,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7710725043457625358",
   "title": "Scope a new DevOps project live",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7710725043457625358",
     "published": "2026-11-21",
     "lengthS": 9,
     "kind": "announcement",
     "obs": {
      "24h": {
       "views": 1182,
       "readAgeH": 156.0
      }
     },
     "latest": {
      "views": 1182,
      "likes": 68,
      "comments": 3,
      "readAgeH": 156.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "s19-briefs-without-steps",
   "title": "Why My DevOps Project Briefs Have No Step-by-Step",
   "batch": "standin",
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7707159946277801230",
     "published": "2026-11-21T08:00:00-08:00",
     "lengthS": 99,
     "obs": {
      "24h": {
       "views": 415,
       "readAgeH": 156.0
      }
     },
     "latest": {
      "views": 415,
      "likes": 22,
      "comments": 0,
      "readAgeH": 156.0
     }
    },
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=JDu9PUv6Cy4",
     "published": "2026-11-21T08:00:00-08:00",
     "lengthS": 100,
     "obs": {
      "24h": {
       "views": 14,
       "readAgeH": 156.0
      }
     },
     "latest": {
      "views": 14,
      "comments": 0,
      "readAgeH": 156.0
     }
    }
   ],
   "packaging": {
    "impressions": 140,
    "ctr": 0.0143,
    "avdS": 10.6,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7710541493987069198",
   "title": "Q&A livestream at 1pm PST",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7710541493987069198",
     "published": "2026-11-21",
     "lengthS": null,
     "kind": "announcement",
     "obs": {
      "24h": {
       "views": 136,
       "readAgeH": 156.0
      }
     },
     "latest": {
      "views": 136,
      "likes": 2,
      "comments": 0,
      "readAgeH": 156.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-KyIoI5NOQWA",
   "title": "November 21, 2026",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=KyIoI5NOQWA",
     "published": "2026-11-21",
     "lengthS": 10,
     "obs": {
      "24h": {
       "views": 111,
       "readAgeH": 156.0
      }
     },
     "latest": {
      "views": 111,
      "comments": 0,
      "readAgeH": 156.0
     }
    }
   ],
   "packaging": {
    "impressions": 16,
    "ctr": 0.0625,
    "avdS": 3.1,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "m03s-no-it-background",
   "title": "Can You Get Into DevOps With No IT Background by 2027?",
   "batch": "standin",
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7707159736273177869",
     "published": "2026-11-20T08:00:00-08:00",
     "lengthS": 175,
     "obs": {
      "24h": {
       "views": 518,
       "readAgeH": 180.0
      },
      "7d": {
       "views": 518,
       "likes": 28,
       "comments": 4,
       "readAgeH": 180.0
      }
     },
     "latest": {
      "views": 518,
      "likes": 28,
      "comments": 4,
      "readAgeH": 180.0
     }
    },
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=zSl1DbxXqeg",
     "published": "2026-11-20T08:00:00-08:00",
     "lengthS": 176,
     "obs": {
      "24h": {
       "views": 42,
       "readAgeH": 24
      },
      "7d": {
       "views": 87,
       "comments": 0,
       "readAgeH": 180.0
      }
     },
     "latest": {
      "views": 87,
      "comments": 0,
      "readAgeH": 180.0
     }
    }
   ],
   "packaging": {
    "impressions": 615,
    "ctr": 0.0358,
    "avdS": 29.8,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "s07-failed-aws-cert",
   "title": "I Failed the AWS Cert. Projects Got Me Into DevOps",
   "batch": "standin",
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7707157890875788558",
     "published": "2026-11-19T08:00:00-08:00",
     "lengthS": 58,
     "obs": {
      "24h": {
       "views": 1756,
       "readAgeH": 204.0
      },
      "7d": {
       "views": 1756,
       "likes": 91,
       "comments": 9,
       "readAgeH": 204.0
      }
     },
     "latest": {
      "views": 1756,
      "likes": 91,
      "comments": 9,
      "readAgeH": 204.0
     }
    },
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=QfM4QGWdr6I",
     "published": "2026-11-19T08:00:00-08:00",
     "lengthS": 59,
     "obs": {
      "24h": {
       "views": 32,
       "readAgeH": 24
      },
      "7d": {
       "views": 50,
       "comments": 0,
       "readAgeH": 204.0
      }
     },
     "latest": {
      "views": 50,
      "comments": 0,
      "readAgeH": 204.0
     }
    }
   ],
   "packaging": {
    "impressions": 324,
    "ctr": 0.0093,
    "avdS": 10.8,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "s01-tie-answers-to-projects",
   "title": "Tie Every Interview Question Back to Your Projects",
   "batch": "standin",
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7707156969538342157",
     "published": "2026-11-18T08:00:00-08:00",
     "lengthS": 92,
     "obs": {
      "24h": {
       "views": 741,
       "readAgeH": 228.0
      },
      "7d": {
       "views": 741,
       "likes": 46,
       "comments": 2,
       "readAgeH": 228.0
      }
     },
     "latest": {
      "views": 741,
      "likes": 46,
      "comments": 2,
      "readAgeH": 228.0
     }
    },
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=s42Xpr8mHWU",
     "published": "2026-11-18T08:00:00-08:00",
     "lengthS": 93,
     "obs": {
      "24h": {
       "views": 1,
       "readAgeH": 24
      },
      "7d": {
       "views": 4,
       "comments": 0,
       "readAgeH": 228.0
      }
     },
     "latest": {
      "views": 4,
      "comments": 0,
      "readAgeH": 228.0
     }
    }
   ],
   "packaging": {
    "impressions": 64,
    "ctr": 0.0,
    "avdS": 28.1,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "s03-daughters-first-vm",
   "title": "My Daughter Feared AI. 2 Hours Later, a Linux VM",
   "batch": "standin",
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7707156028860796174",
     "published": "2026-11-17T08:00:00-08:00",
     "lengthS": 49,
     "obs": {
      "24h": {
       "views": 918,
       "readAgeH": 252.0
      },
      "7d": {
       "views": 918,
       "likes": 34,
       "comments": 1,
       "readAgeH": 252.0
      }
     },
     "latest": {
      "views": 918,
      "likes": 34,
      "comments": 1,
      "readAgeH": 252.0
     }
    },
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=48tlKhMh8SY",
     "published": "2026-11-17T08:00:00-08:00",
     "lengthS": 50,
     "obs": {
      "24h": {
       "views": 3,
       "readAgeH": 24
      },
      "7d": {
       "views": 19,
       "comments": 0,
       "readAgeH": 252.0
      }
     },
     "latest": {
      "views": 19,
      "comments": 0,
      "readAgeH": 252.0
     }
    }
   ],
   "packaging": {
    "impressions": 118,
    "ctr": 0.0085,
    "avdS": 21.2,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "m02-16x9-ai-flooded-hiring",
   "title": "Why DevOps Jobs Are Harder to Get Right Now",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=E763xtXEv2c",
     "published": "2026-11-17T08:00:00-08:00",
     "lengthS": 200,
     "kind": "video",
     "obs": {
      "24h": {
       "views": 26,
       "readAgeH": 24
      },
      "7d": {
       "views": 117,
       "comments": 0,
       "readAgeH": 252.0
      }
     },
     "latest": {
      "views": 117,
      "comments": 0,
      "readAgeH": 252.0
     }
    }
   ],
   "packaging": {
    "impressions": 2790,
    "ctr": 0.009,
    "avdS": 32.0,
    "homeImpressions": 289,
    "format": "mid",
    "window": "impressions/ctr/home: Oct 31-Nov 27 (youtube-ctr-by-format.json); avdS: watch hours/views Oct 30-Nov 26 (youtube-content-28d-sheet1.csv)"
   }
  },
  {
   "id": "s18-ai-ending-cloud-engineering",
   "title": "Will AI Eliminate Cloud Engineering in 5 Years?",
   "batch": "standin",
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7707155245163400461",
     "published": "2026-11-16T08:00:00-08:00",
     "lengthS": 80,
     "obs": {
      "24h": {
       "views": 1653,
       "readAgeH": 108.0
      },
      "7d": {
       "views": 1927,
       "likes": 84,
       "comments": 0,
       "shares": 2,
       "readAgeH": 276.0
      }
     },
     "latest": {
      "views": 1927,
      "likes": 84,
      "comments": 0,
      "shares": 2,
      "readAgeH": 276.0
     }
    },
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=PrPzAqbLnXU",
     "published": "2026-11-16T08:00:00-08:00",
     "lengthS": 81,
     "obs": {
      "24h": {
       "views": 67,
       "readAgeH": 24
      },
      "7d": {
       "views": 160,
       "comments": 0,
       "readAgeH": 276.0
      }
     },
     "latest": {
      "views": 160,
      "comments": 0,
      "readAgeH": 276.0
     }
    }
   ],
   "packaging": {
    "impressions": 794,
    "ctr": 0.063,
    "avdS": 28.5,
    "homeImpressions": 67,
    "format": "short",
    "window": "impressions/ctr/home: Oct 31-Nov 27 (youtube-ctr-by-format.json); avdS: watch hours/views Oct 30-Nov 26 (youtube-content-28d-sheet1.csv)"
   }
  },
  {
   "id": "s02-80k-family-san-diego",
   "title": "$80K for a Family of Four in San Diego Wasn't Enough",
   "batch": "standin",
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7707154340699589901",
     "published": "2026-11-15T08:00:00-08:00",
     "lengthS": 56,
     "obs": {
      "24h": {
       "views": 2707,
       "readAgeH": 31.1
      },
      "7d": {
       "views": 4674,
       "likes": 199,
       "comments": 6,
       "shares": 5,
       "readAgeH": 300.0
      }
     },
     "latest": {
      "views": 4674,
      "likes": 199,
      "comments": 6,
      "shares": 5,
      "readAgeH": 300.0
     }
    },
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=EpdbnVfwZik",
     "published": "2026-11-15T08:00:00-08:00",
     "lengthS": 57,
     "obs": {
      "24h": {
       "views": 6,
       "readAgeH": 24
      },
      "7d": {
       "views": 7,
       "comments": 0,
       "readAgeH": 300.0
      }
     },
     "latest": {
      "views": 7,
      "comments": 0,
      "readAgeH": 300.0
     }
    }
   ],
   "packaging": {
    "impressions": 52,
    "ctr": 0.0385,
    "avdS": 26.4,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7703440683134192909",
   "title": "What a DevOps engineer actually does",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7703440683134192909",
     "published": "2026-11-14",
     "lengthS": 36,
     "obs": {
      "24h": {
       "views": 562,
       "readAgeH": 55.1
      },
      "7d": {
       "views": 690,
       "likes": 26,
       "comments": 1,
       "readAgeH": 324.0
      }
     },
     "latest": {
      "views": 690,
      "likes": 26,
      "comments": 1,
      "readAgeH": 324.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-A9CtAJ1_jYM",
   "title": "What a DevOps Engineer Actually Does",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=A9CtAJ1_jYM",
     "published": "2026-11-14",
     "lengthS": 37,
     "obs": {
      "24h": {
       "views": 95,
       "readAgeH": 324.0
      },
      "7d": {
       "views": 95,
       "comments": 0,
       "readAgeH": 324.0
      }
     },
     "latest": {
      "views": 95,
      "comments": 0,
      "readAgeH": 324.0
     }
    }
   ],
   "packaging": {
    "impressions": 652,
    "ctr": 0.0184,
    "avdS": 10.3,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7703440567765683470",
   "title": "I wanted to be a musician. Now I do DevOps",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7703440567765683470",
     "published": "2026-11-13",
     "lengthS": 92,
     "obs": {
      "24h": {
       "views": 129,
       "readAgeH": 79.1
      },
      "7d": {
       "views": 160,
       "likes": 3,
       "comments": 4,
       "readAgeH": 348.0
      }
     },
     "latest": {
      "views": 160,
      "likes": 3,
      "comments": 4,
      "readAgeH": 348.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-YzBGS1Nk7w0",
   "title": "I Wanted to Be a Musician. Now I Do DevOps",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=YzBGS1Nk7w0",
     "published": "2026-11-13",
     "lengthS": 93,
     "obs": {
      "24h": {
       "views": 2,
       "readAgeH": 36.0
      },
      "7d": {
       "views": 6,
       "comments": 0,
       "readAgeH": 348.0
      }
     },
     "latest": {
      "views": 6,
      "comments": 0,
      "readAgeH": 348.0
     }
    }
   ],
   "packaging": {
    "impressions": 96,
    "ctr": 0.0,
    "avdS": 2.0,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7703440320775605517",
   "title": "From racking switches to infrastructure as code",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7703440320775605517",
     "published": "2026-11-12",
     "lengthS": 96,
     "obs": {
      "24h": {
       "views": 313,
       "readAgeH": 60.0
      },
      "7d": {
       "views": 365,
       "likes": 15,
       "comments": 0,
       "readAgeH": 372.0
      }
     },
     "latest": {
      "views": 365,
      "likes": 15,
      "comments": 0,
      "readAgeH": 372.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-tS88BA_n5W0",
   "title": "From Racking Switches to Infrastructure as Code",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=tS88BA_n5W0",
     "published": "2026-11-12",
     "lengthS": 97,
     "obs": {
      "24h": {
       "views": 22,
       "readAgeH": 60.0
      },
      "7d": {
       "views": 37,
       "comments": 0,
       "readAgeH": 372.0
      }
     },
     "latest": {
      "views": 37,
      "comments": 0,
      "readAgeH": 372.0
     }
    }
   ],
   "packaging": {
    "impressions": 328,
    "ctr": 0.0183,
    "avdS": 26.5,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7703440185576525069",
   "title": "I learned Vim because VS Code ate my RAM",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7703440185576525069",
     "published": "2026-11-11",
     "lengthS": 59,
     "obs": {
      "24h": {
       "views": 170,
       "readAgeH": 396.0
      },
      "7d": {
       "views": 170,
       "likes": 2,
       "comments": 0,
       "readAgeH": 396.0
      }
     },
     "latest": {
      "views": 170,
      "likes": 2,
      "comments": 0,
      "readAgeH": 396.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-RQsdsw5nxYA",
   "title": "I Learned Vim Because VS Code Ate My RAM",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=RQsdsw5nxYA",
     "published": "2026-11-11",
     "lengthS": 60,
     "obs": {
      "24h": {
       "views": 40,
       "readAgeH": 84.0
      },
      "7d": {
       "views": 49,
       "comments": 0,
       "readAgeH": 396.0
      }
     },
     "latest": {
      "views": 49,
      "comments": 0,
      "readAgeH": 396.0
     }
    }
   ],
   "packaging": {
    "impressions": 359,
    "ctr": 0.0195,
    "avdS": 10.5,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7703440047302790413",
   "title": "Interview nerves get easier with reps",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7703440047302790413",
     "published": "2026-11-10",
     "lengthS": 70,
     "obs": {
      "24h": {
       "views": 171,
       "readAgeH": 420.0
      },
      "7d": {
       "views": 171,
       "likes": 2,
       "comments": 0,
       "readAgeH": 420.0
      }
     },
     "latest": {
      "views": 171,
      "likes": 2,
      "comments": 0,
      "readAgeH": 420.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-EToCy6QlknI",
   "title": "Interview Nerves Get Easier With Reps",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=EToCy6QlknI",
     "published": "2026-11-10",
     "lengthS": 71,
     "obs": {
      "24h": {
       "views": 9,
       "readAgeH": 108.0
      },
      "7d": {
       "views": 10,
       "comments": 0,
       "readAgeH": 420.0
      }
     },
     "latest": {
      "views": 10,
      "comments": 0,
      "readAgeH": 420.0
     }
    }
   ],
   "packaging": {
    "impressions": 68,
    "ctr": 0.0,
    "avdS": 5.7,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7706239237552639246",
   "title": "SSH keys: what goes where?",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7706239237552639246",
     "published": "2026-11-09",
     "lengthS": 98,
     "obs": {
      "24h": {
       "views": 338,
       "readAgeH": 132.0
      },
      "7d": {
       "views": 382,
       "likes": 19,
       "comments": 2,
       "readAgeH": 444.0
      }
     },
     "latest": {
      "views": 382,
      "likes": 19,
      "comments": 2,
      "readAgeH": 444.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "tiktok-7703439906093206797",
   "title": "Your portfolio project cannot be a tutorial",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7703439906093206797",
     "published": "2026-11-09",
     "lengthS": 54,
     "obs": {
      "24h": {
       "views": 828,
       "readAgeH": 132.0
      },
      "7d": {
       "views": 880,
       "likes": 53,
       "comments": 1,
       "readAgeH": 444.0
      }
     },
     "latest": {
      "views": 880,
      "likes": 53,
      "comments": 1,
      "readAgeH": 444.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-MxNy1nFzKoY",
   "title": "SSH keys: What goes where?",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=MxNy1nFzKoY",
     "published": "2026-11-09",
     "lengthS": 99,
     "obs": {
      "24h": {
       "views": 76,
       "readAgeH": 132.0
      },
      "7d": {
       "views": 76,
       "comments": 0,
       "readAgeH": 444.0
      }
     },
     "latest": {
      "views": 76,
      "comments": 0,
      "readAgeH": 444.0
     }
    }
   ],
   "packaging": {
    "impressions": 532,
    "ctr": 0.021,
    "avdS": 18.4,
    "homeImpressions": 12,
    "format": "short",
    "window": "impressions/ctr/home: Oct 31-Nov 27 (youtube-ctr-by-format.json); avdS: watch hours/views Oct 30-Nov 26 (youtube-content-28d-sheet1.csv)"
   }
  },
  {
   "id": "youtube-WVp70pikiKQ",
   "title": "Your Portfolio Project Can't Be a Tutorial",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=WVp70pikiKQ",
     "published": "2026-11-09",
     "lengthS": 55,
     "obs": {
      "24h": {
       "views": 17,
       "readAgeH": 132.0
      },
      "7d": {
       "views": 25,
       "comments": 0,
       "readAgeH": 444.0
      }
     },
     "latest": {
      "views": 25,
      "comments": 0,
      "readAgeH": 444.0
     }
    }
   ],
   "packaging": {
    "impressions": 212,
    "ctr": 0.0094,
    "avdS": 15.5,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7703439813919132941",
   "title": "AI writes more code, so DevOps demand went up",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7703439813919132941",
     "published": "2026-11-08",
     "lengthS": 37,
     "obs": {
      "24h": {
       "views": 315,
       "readAgeH": 156.0
      },
      "7d": {
       "views": 335,
       "likes": 17,
       "comments": 0,
       "readAgeH": 468.0
      }
     },
     "latest": {
      "views": 335,
      "likes": 17,
      "comments": 0,
      "readAgeH": 468.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-cKkJrzm_J0o",
   "title": "AI Writes More Code, So DevOps Demand Went Up",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=cKkJrzm_J0o",
     "published": "2026-11-08",
     "lengthS": 38,
     "obs": {
      "24h": {
       "views": 310,
       "readAgeH": 156.0
      },
      "7d": {
       "views": 317,
       "comments": 0,
       "readAgeH": 468.0
      }
     },
     "latest": {
      "views": 317,
      "comments": 0,
      "readAgeH": 468.0
     }
    }
   ],
   "packaging": {
    "impressions": 346,
    "ctr": 0.0173,
    "avdS": 11.3,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7705530485946010893",
   "title": "LIVE starts in 30 minutes",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7705530485946010893",
     "published": "2026-11-07",
     "lengthS": null,
     "kind": "announcement",
     "obs": {
      "24h": {
       "views": 338,
       "readAgeH": 180.0
      },
      "7d": {
       "views": 338,
       "likes": 3,
       "comments": 0,
       "shares": 1,
       "readAgeH": 180.0
      }
     },
     "latest": {
      "views": 357,
      "likes": 3,
      "comments": 0,
      "readAgeH": 492.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "tiktok-7703439718049991949",
   "title": "What roles are you ready for? The scary ones",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7703439718049991949",
     "published": "2026-11-07",
     "lengthS": 60,
     "obs": {
      "24h": {
       "views": 338,
       "readAgeH": 180.0
      },
      "7d": {
       "views": 338,
       "likes": 13,
       "comments": 0,
       "shares": 1,
       "readAgeH": 180.0
      }
     },
     "latest": {
      "views": 357,
      "likes": 15,
      "comments": 0,
      "readAgeH": 492.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-m4LZoGpXQ7w",
   "title": "Live stream starts in 30 minutes",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=m4LZoGpXQ7w",
     "published": "2026-11-07",
     "lengthS": 3,
     "obs": {
      "24h": {
       "views": 10,
       "readAgeH": 180.0
      },
      "7d": {
       "views": 10,
       "likes": 0,
       "comments": 0,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 7,
       "readAgeH": 180.0
      }
     },
     "latest": {
      "views": 10,
      "comments": 0,
      "readAgeH": 492.0
     }
    }
   ],
   "packaging": {
    "impressions": 90,
    "ctr": 0.0,
    "avdS": 1.6,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "youtube-4_nlkl1zE00",
   "title": "What Roles Are You Ready For? The Scary Ones",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=4_nlkl1zE00",
     "published": "2026-11-07",
     "lengthS": 61,
     "obs": {
      "24h": {
       "views": 18,
       "readAgeH": 180.0
      },
      "7d": {
       "views": 18,
       "likes": 1,
       "comments": 0,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 33,
       "readAgeH": 180.0
      }
     },
     "latest": {
      "views": 20,
      "comments": 0,
      "readAgeH": 492.0
     }
    }
   ],
   "packaging": {
    "impressions": 70,
    "ctr": 0.0,
    "avdS": 14.5,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7703439655131155725",
   "title": "Comic Sans in the year of our lord 2026",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7703439655131155725",
     "published": "2026-11-06",
     "lengthS": 21,
     "obs": {
      "24h": {
       "views": 322,
       "readAgeH": 204.0
      },
      "7d": {
       "views": 322,
       "likes": 10,
       "comments": 3,
       "shares": 0,
       "readAgeH": 204.0
      }
     },
     "latest": {
      "views": 345,
      "likes": 10,
      "comments": 3,
      "readAgeH": 516.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-T-8RiGe9pQI",
   "title": "Comic Sans in the Year of Our Lord 2026",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=T-8RiGe9pQI",
     "published": "2026-11-06",
     "lengthS": 22,
     "obs": {
      "24h": {
       "views": 429,
       "readAgeH": 204.0
      },
      "7d": {
       "views": 429,
       "likes": 2,
       "comments": 1,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 13,
       "readAgeH": 204.0
      }
     },
     "latest": {
      "views": 430,
      "comments": 1,
      "readAgeH": 516.0
     }
    }
   ],
   "packaging": {
    "impressions": 121,
    "ctr": 0.0165,
    "avdS": 7.4,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7703439582586473742",
   "title": "AI wrote 800 lines. The fix needed 50",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7703439582586473742",
     "published": "2026-11-05",
     "lengthS": 56,
     "obs": {
      "24h": {
       "views": 690,
       "readAgeH": 228.0
      },
      "7d": {
       "views": 690,
       "likes": 19,
       "comments": 1,
       "shares": 2,
       "readAgeH": 228.0
      }
     },
     "latest": {
      "views": 711,
      "likes": 19,
      "comments": 1,
      "readAgeH": 540.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-kKLGHiCIa6w",
   "title": "AI Wrote 800 Lines. The Fix Needed 50",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=kKLGHiCIa6w",
     "published": "2026-11-05",
     "lengthS": 57,
     "obs": {
      "24h": {
       "views": 31,
       "readAgeH": 228.0
      },
      "7d": {
       "views": 31,
       "likes": 0,
       "comments": 1,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 33,
       "readAgeH": 228.0
      }
     },
     "latest": {
      "views": 31,
      "comments": 1,
      "readAgeH": 540.0
     }
    }
   ],
   "packaging": {
    "impressions": 108,
    "ctr": 0.0,
    "avdS": 14.8,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7703439444015074573",
   "title": "Applicant 499 rarely gets seen",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7703439444015074573",
     "published": "2026-11-04",
     "lengthS": 30,
     "obs": {
      "24h": {
       "views": 365,
       "readAgeH": 252.0
      },
      "7d": {
       "views": 365,
       "likes": 11,
       "comments": 0,
       "shares": 0,
       "readAgeH": 252.0
      }
     },
     "latest": {
      "views": 383,
      "likes": 12,
      "comments": 0,
      "readAgeH": 564.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-aEPKaQFKh0E",
   "title": "Applicant 499 Rarely Gets Seen. Sort by Newest",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=aEPKaQFKh0E",
     "published": "2026-11-04",
     "lengthS": 31,
     "obs": {
      "24h": {
       "views": 5,
       "readAgeH": 252.0
      },
      "7d": {
       "views": 5,
       "likes": 0,
       "comments": 0,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 33,
       "readAgeH": 252.0
      }
     },
     "latest": {
      "views": 5,
      "comments": 0,
      "readAgeH": 564.0
     }
    }
   ],
   "packaging": {
    "impressions": 24,
    "ctr": 0.0,
    "avdS": 7.8,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7703439140255304973",
   "title": "AI gets you to average",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7703439140255304973",
     "published": "2026-11-03",
     "lengthS": 65,
     "obs": {
      "24h": {
       "views": 462,
       "readAgeH": 276.0
      },
      "7d": {
       "views": 462,
       "likes": 19,
       "comments": 2,
       "shares": 1,
       "readAgeH": 276.0
      }
     },
     "latest": {
      "views": 475,
      "likes": 19,
      "comments": 2,
      "readAgeH": 588.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-ElQvi1YyhlM",
   "title": "AI Gets You to Average. Getting Past It Is on You",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=ElQvi1YyhlM",
     "published": "2026-11-03",
     "lengthS": 66,
     "obs": {
      "24h": {
       "views": 41,
       "readAgeH": 276.0
      },
      "7d": {
       "views": 41,
       "likes": 0,
       "comments": 0,
       "shares": 0,
       "follows": 2,
       "avgWatchS": 27,
       "readAgeH": 276.0
      }
     },
     "latest": {
      "views": 41,
      "comments": 0,
      "readAgeH": 588.0
     }
    }
   ],
   "packaging": {
    "impressions": 59,
    "ctr": 0.0339,
    "avdS": 14.4,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7703438824826785037",
   "title": "50 rejections for a $20K raise",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7703438824826785037",
     "published": "2026-11-02",
     "lengthS": 82,
     "obs": {
      "24h": {
       "views": 258,
       "readAgeH": 612.0
      },
      "7d": {
       "views": 258,
       "likes": 11,
       "comments": 0,
       "readAgeH": 612.0
      }
     },
     "latest": {
      "views": 258,
      "likes": 11,
      "comments": 0,
      "readAgeH": 612.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-6ti6K0hKdKs",
   "title": "50 Rejections for a $20K Raise? I'll Take It",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=6ti6K0hKdKs",
     "published": "2026-11-02",
     "lengthS": 83,
     "obs": {
      "24h": {
       "views": 6,
       "readAgeH": 300.0
      },
      "7d": {
       "views": 6,
       "likes": 0,
       "comments": 0,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 5,
       "readAgeH": 300.0
      }
     },
     "latest": {
      "views": 8,
      "comments": 0,
      "readAgeH": 612.0
     }
    }
   ],
   "packaging": {
    "impressions": 49,
    "ctr": 0.0,
    "avdS": 2.0,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "youtube-aCYDN68eSH8",
   "title": "Free DevOps portfolio project today at 1 pm",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=aCYDN68eSH8",
     "published": "2026-10-24",
     "lengthS": 23,
     "obs": {
      "24h": {
       "views": 59,
       "readAgeH": 516.0
      },
      "7d": {
       "views": 59,
       "likes": 0,
       "comments": 0,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 11,
       "readAgeH": 516.0
      },
      "28d": {
       "views": 65,
       "comments": 0,
       "readAgeH": 828.0
      }
     },
     "latest": {
      "views": 65,
      "comments": 0,
      "readAgeH": 828.0
     }
    }
   ],
   "packaging": {
    "impressions": 80,
    "ctr": 0.0375,
    "avdS": 5.9,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7700304413340093709",
   "title": "Free devops portfolio project The most common question I get is, What kind of De\u2026",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7700304413340093709",
     "published": "2026-10-24",
     "lengthS": null,
     "obs": {
      "24h": {
       "views": 936,
       "readAgeH": 516.0
      },
      "7d": {
       "views": 936,
       "likes": 32,
       "comments": 3,
       "shares": 0,
       "readAgeH": 516.0
      }
     },
     "latest": {
      "views": 936,
      "likes": 32,
      "comments": 3,
      "shares": 0,
      "readAgeH": 516.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-oMk1VxiYCtk",
   "title": "I Don't Use Arch btw",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=oMk1VxiYCtk",
     "published": "2026-10-21",
     "lengthS": 51,
     "obs": {
      "24h": {
       "views": 15,
       "readAgeH": 588.0
      },
      "7d": {
       "views": 15,
       "likes": 0,
       "comments": 0,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 22,
       "readAgeH": 588.0
      },
      "28d": {
       "views": 16,
       "comments": 0,
       "readAgeH": 900.0
      }
     },
     "latest": {
      "views": 16,
      "comments": 0,
      "readAgeH": 900.0
     }
    }
   ],
   "packaging": {
    "impressions": 14,
    "ctr": 0.0,
    "avdS": 9.8,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "youtube-buvs3b17F5Y",
   "title": "3 Questions Every Resume Bullet Should Answer",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=buvs3b17F5Y",
     "published": "2026-10-21",
     "lengthS": 41,
     "obs": {
      "24h": {
       "views": 7,
       "readAgeH": 588.0
      },
      "7d": {
       "views": 7,
       "likes": 0,
       "comments": 0,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 12,
       "readAgeH": 588.0
      },
      "28d": {
       "views": 8,
       "comments": 0,
       "readAgeH": 900.0
      }
     },
     "latest": {
      "views": 8,
      "comments": 0,
      "readAgeH": 900.0
     }
    }
   ],
   "packaging": {
    "impressions": 20,
    "ctr": 0.0,
    "avdS": 8.3,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "youtube-QGdYtlPmHCw",
   "title": "List Your DevOps Project as Your Latest Job",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=QGdYtlPmHCw",
     "published": "2026-10-21",
     "lengthS": 115,
     "obs": {
      "24h": {
       "views": 27,
       "readAgeH": 588.0
      },
      "7d": {
       "views": 27,
       "likes": 1,
       "comments": 0,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 41,
       "readAgeH": 588.0
      },
      "28d": {
       "views": 28,
       "comments": 0,
       "readAgeH": 900.0
      }
     },
     "latest": {
      "views": 28,
      "comments": 0,
      "readAgeH": 900.0
     }
    }
   ],
   "packaging": {
    "impressions": 104,
    "ctr": 0.0192,
    "avdS": 14.6,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "youtube-LZKAdeIs_eI",
   "title": "No Production Experience? Build a Small Model",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=LZKAdeIs_eI",
     "published": "2026-10-21",
     "lengthS": 47,
     "obs": {
      "24h": {
       "views": 15,
       "readAgeH": 588.0
      },
      "7d": {
       "views": 15,
       "likes": 2,
       "comments": 0,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 60,
       "readAgeH": 588.0
      },
      "28d": {
       "views": 15,
       "comments": 0,
       "readAgeH": 900.0
      }
     },
     "latest": {
      "views": 15,
      "comments": 0,
      "readAgeH": 900.0
     }
    }
   ],
   "packaging": {
    "impressions": 14,
    "ctr": 0.0,
    "avdS": null,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "youtube-fDwXQKb4huU",
   "title": "Practice Interview Answers Out Loud",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=fDwXQKb4huU",
     "published": "2026-10-21",
     "lengthS": 52,
     "obs": {
      "24h": {
       "views": 4,
       "readAgeH": 588.0
      },
      "7d": {
       "views": 4,
       "likes": 0,
       "comments": 0,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 28,
       "readAgeH": 588.0
      },
      "28d": {
       "views": 4,
       "comments": 0,
       "readAgeH": 900.0
      }
     },
     "latest": {
      "views": 4,
      "comments": 0,
      "readAgeH": 900.0
     }
    }
   ],
   "packaging": {
    "impressions": 7,
    "ctr": 0.0,
    "avdS": null,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "youtube-TaQ6UjN90Eo",
   "title": "How to Tell Your Interview Is Going Well",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=TaQ6UjN90Eo",
     "published": "2026-10-21",
     "lengthS": 93,
     "obs": {
      "24h": {
       "views": 24,
       "readAgeH": 588.0
      },
      "7d": {
       "views": 24,
       "likes": 0,
       "comments": 0,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 65,
       "readAgeH": 588.0
      },
      "28d": {
       "views": 27,
       "comments": 0,
       "readAgeH": 900.0
      }
     },
     "latest": {
      "views": 27,
      "comments": 0,
      "readAgeH": 900.0
     }
    }
   ],
   "packaging": {
    "impressions": 75,
    "ctr": 0.0533,
    "avdS": 16.6,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "youtube-e7jFI0EqhIw",
   "title": "A Nice Interview Isn't a Job Offer",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=e7jFI0EqhIw",
     "published": "2026-10-21",
     "lengthS": 25,
     "obs": {
      "24h": {
       "views": 9,
       "readAgeH": 588.0
      },
      "7d": {
       "views": 9,
       "likes": 0,
       "comments": 0,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 16,
       "readAgeH": 588.0
      },
      "28d": {
       "views": 9,
       "comments": 0,
       "readAgeH": 900.0
      }
     },
     "latest": {
      "views": 9,
      "comments": 0,
      "readAgeH": 900.0
     }
    }
   ],
   "packaging": {
    "impressions": 9,
    "ctr": 0.0,
    "avdS": 0.7,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "tiktok-7699223881990638862",
   "title": "I don't use Arch btw. Somebody asked what OS I prefer. macOS right now, because \u2026",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7699223881990638862",
     "published": "2026-10-21",
     "lengthS": null,
     "obs": {
      "24h": {
       "views": 439,
       "readAgeH": 588.0
      },
      "7d": {
       "views": 439,
       "likes": 17,
       "comments": 1,
       "shares": 0,
       "readAgeH": 588.0
      }
     },
     "latest": {
      "views": 439,
      "likes": 17,
      "comments": 1,
      "shares": 0,
      "readAgeH": 588.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "tiktok-7699223293320039693",
   "title": "Don't just tell me you can do X, Y and Z. Tell me why you did it and how well it\u2026",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7699223293320039693",
     "published": "2026-10-21",
     "lengthS": null,
     "obs": {
      "24h": {
       "views": 333,
       "readAgeH": 588.0
      },
      "7d": {
       "views": 333,
       "likes": 22,
       "comments": 0,
       "shares": 1,
       "readAgeH": 588.0
      }
     },
     "latest": {
      "views": 333,
      "likes": 22,
      "comments": 0,
      "shares": 1,
      "readAgeH": 588.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "tiktok-7699220790675377421",
   "title": "Nice isn't a yes. Most interviewers stay polite whether you're landing it or not\u2026",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "tiktok",
     "url": "https://www.tiktok.com/@darrelltang/video/7699220790675377421",
     "published": "2026-10-21",
     "lengthS": null,
     "obs": {
      "24h": {
       "views": 320,
       "readAgeH": 588.0
      },
      "7d": {
       "views": 320,
       "likes": 7,
       "comments": 0,
       "shares": 0,
       "readAgeH": 588.0
      }
     },
     "latest": {
      "views": 320,
      "likes": 7,
      "comments": 0,
      "shares": 0,
      "readAgeH": 588.0
     }
    }
   ],
   "packaging": null
  },
  {
   "id": "youtube-wJblx-eNEiA",
   "title": "DevOps Interview Practice With an AI",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=wJblx-eNEiA",
     "published": "2026-10-04",
     "lengthS": 1435,
     "kind": "video",
     "obs": {
      "24h": {
       "views": 55,
       "readAgeH": 996.0
      },
      "7d": {
       "views": 55,
       "likes": 1,
       "comments": 1,
       "shares": 0,
       "follows": 1,
       "avgWatchS": 158,
       "readAgeH": 996.0
      },
      "28d": {
       "views": 55,
       "likes": 1,
       "comments": 1,
       "shares": 0,
       "follows": 1,
       "avgWatchS": 158,
       "readAgeH": 996.0
      }
     },
     "latest": {
      "views": 59,
      "comments": 1,
      "readAgeH": 1308.0
     }
    }
   ],
   "packaging": {
    "impressions": 307,
    "ctr": 0.0358,
    "avdS": 158,
    "homeImpressions": null,
    "format": "long",
    "window": "lifetime to Nov 14 (context/analytics-data/2026-11-14/youtube-*-lifetime-sheet1.csv)"
   }
  },
  {
   "id": "youtube-EGBn7Fsrpos",
   "title": "AI Gets You to Average. Judgment Gets You Further.",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=EGBn7Fsrpos",
     "published": "2026-09-22",
     "lengthS": 45,
     "obs": {
      "24h": {
       "views": 813,
       "readAgeH": 1284.0
      },
      "7d": {
       "views": 813,
       "likes": 9,
       "comments": 0,
       "shares": 7,
       "follows": 2,
       "avgWatchS": 46,
       "readAgeH": 1284.0
      },
      "28d": {
       "views": 813,
       "likes": 9,
       "comments": 0,
       "shares": 7,
       "follows": 2,
       "avgWatchS": 46,
       "readAgeH": 1284.0
      }
     },
     "latest": {
      "views": 813,
      "comments": 0,
      "readAgeH": 1596.0
     }
    }
   ],
   "packaging": {
    "impressions": 15,
    "ctr": 0.0,
    "avdS": null,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "youtube-3Luzcx_AYEA",
   "title": "Use AI for DevOps Syntax, Not Decisions",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=3Luzcx_AYEA",
     "published": "2026-09-21",
     "lengthS": 70,
     "obs": {
      "24h": {
       "views": 35,
       "readAgeH": 1308.0
      },
      "7d": {
       "views": 35,
       "likes": 0,
       "comments": 0,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 25,
       "readAgeH": 1308.0
      },
      "28d": {
       "views": 35,
       "likes": 0,
       "comments": 0,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 25,
       "readAgeH": 1308.0
      }
     },
     "latest": {
      "views": 36,
      "comments": 0,
      "readAgeH": 1620.0
     }
    }
   ],
   "packaging": {
    "impressions": 26,
    "ctr": 0.0,
    "avdS": 0.4,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "youtube-DjKmPpf7p98",
   "title": "DevOps Projects: Pick One You Can Actually Defend",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=DjKmPpf7p98",
     "published": "2026-09-19",
     "lengthS": 1047,
     "kind": "video",
     "obs": {
      "24h": {
       "views": 116,
       "readAgeH": 1356.0
      },
      "7d": {
       "views": 116,
       "likes": 4,
       "comments": 1,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 170,
       "readAgeH": 1356.0
      },
      "28d": {
       "views": 116,
       "likes": 4,
       "comments": 1,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 170,
       "readAgeH": 1356.0
      }
     },
     "latest": {
      "views": 120,
      "comments": 1,
      "readAgeH": 1668.0
     }
    }
   ],
   "packaging": {
    "impressions": 694,
    "ctr": 0.0317,
    "avdS": 170,
    "homeImpressions": null,
    "format": "long",
    "window": "lifetime to Nov 14 (context/analytics-data/2026-11-14/youtube-*-lifetime-sheet1.csv)"
   }
  },
  {
   "id": "youtube-iNtLknH9Zvk",
   "title": "Sysadmin to DevOps 2026: What Counts, What's the Gap",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=iNtLknH9Zvk",
     "published": "2026-08-23",
     "lengthS": 650,
     "kind": "video",
     "obs": {
      "24h": {
       "views": 28,
       "readAgeH": 2004.0
      },
      "7d": {
       "views": 28,
       "likes": 3,
       "comments": 2,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 231,
       "readAgeH": 2004.0
      },
      "28d": {
       "views": 28,
       "likes": 3,
       "comments": 2,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 231,
       "readAgeH": 2004.0
      }
     },
     "latest": {
      "views": 29,
      "comments": 3,
      "readAgeH": 2316.0
     }
    }
   ],
   "packaging": {
    "impressions": 228,
    "ctr": 0.0526,
    "avdS": 231,
    "homeImpressions": null,
    "format": "long",
    "window": "lifetime to Nov 14 (context/analytics-data/2026-11-14/youtube-*-lifetime-sheet1.csv)"
   }
  },
  {
   "id": "youtube-J7qFsJMxrog",
   "title": "I Can't Give You a DevOps Roadmap",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=J7qFsJMxrog",
     "published": "2026-08-07",
     "lengthS": 67,
     "obs": {
      "24h": {
       "views": 130,
       "readAgeH": 2388.0
      },
      "7d": {
       "views": 130,
       "likes": 1,
       "comments": 1,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 42,
       "readAgeH": 2388.0
      },
      "28d": {
       "views": 130,
       "likes": 1,
       "comments": 1,
       "shares": 0,
       "follows": 0,
       "avgWatchS": 42,
       "readAgeH": 2388.0
      }
     },
     "latest": {
      "views": 130,
      "comments": 1,
      "readAgeH": 2700.0
     }
    }
   ],
   "packaging": {
    "impressions": 2,
    "ctr": 0.0,
    "avdS": null,
    "homeImpressions": null,
    "format": "short",
    "window": "Oct 30-Nov 26 (context/analytics-data/2026-11-27/youtube-content-28d-sheet1.csv); avdS = watch hours/views"
   }
  },
  {
   "id": "youtube-4G1Xk5Xf_II",
   "title": "Git for DevOps: Nodded Along? Merge a Real PR Today",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=4G1Xk5Xf_II",
     "published": "2026-07-28",
     "lengthS": 669,
     "kind": "video",
     "obs": {
      "24h": {
       "views": 53,
       "readAgeH": 2628.0
      },
      "7d": {
       "views": 53,
       "likes": 8,
       "comments": 2,
       "shares": 2,
       "follows": 1,
       "avgWatchS": 147,
       "readAgeH": 2628.0
      },
      "28d": {
       "views": 53,
       "likes": 8,
       "comments": 2,
       "shares": 2,
       "follows": 1,
       "avgWatchS": 147,
       "readAgeH": 2628.0
      }
     },
     "latest": {
      "views": 53,
      "comments": 3,
      "readAgeH": 2940.0
     }
    }
   ],
   "packaging": {
    "impressions": 3485,
    "ctr": 0.0077,
    "avdS": 147,
    "homeImpressions": null,
    "format": "long",
    "window": "lifetime to Nov 14 (context/analytics-data/2026-11-14/youtube-*-lifetime-sheet1.csv)"
   }
  },
  {
   "id": "youtube-WxeneCC3SD8",
   "title": "Ops To DevOps: Stop Guessing Which 2 To Fix",
   "batch": null,
   "labels": {
    "job": null,
    "topic": null,
    "format": null,
    "look": null,
    "opening": null,
    "cta": null
   },
   "tactic": null,
   "posts": [
    {
     "platform": "youtube",
     "url": "https://www.youtube.com/watch?v=WxeneCC3SD8",
     "published": "2026-07-21",
     "lengthS": 602,
     "kind": "video",
     "obs": {
      "24h": {
       "views": 54,
       "readAgeH": 2796.0
      },
      "7d": {
       "views": 54,
       "likes": 9,
       "comments": 1,
       "shares": 2,
       "follows": 11,
       "avgWatchS": 194,
       "readAgeH": 2796.0
      },
      "28d": {
       "views": 54,
       "likes": 9,
       "comments": 1,
       "shares": 2,
       "follows": 11,
       "avgWatchS": 194,
       "readAgeH": 2796.0
      }
     },
     "latest": {
      "views": 55,
      "comments": 1,
      "readAgeH": 3108.0
     }
    }
   ],
   "packaging": {
    "impressions": 188,
    "ctr": 0.1117,
    "avdS": 194,
    "homeImpressions": null,
    "format": "long",
    "window": "lifetime to Nov 14 (context/analytics-data/2026-11-14/youtube-*-lifetime-sheet1.csv)"
   }
  }
 ],
 "notes": [
  "sc01: performance-observations.csv is a blank template (no actual publish times or numbers filled), so every sc01 Post has empty obs and latest null. Published = scheduled 17:00 PT from release-state.json (state 'scheduled'); performance-results.md says publication is not yet verified. Instagram URLs were never recorded.",
  "sc01 labels: format/look = the Sandcastles source video's format/layout (source-packaging.json); opening = the picked Open line and cta = pitch/no pitch (record-list.md). Job, topic and tactic are not recorded anywhere, so null. Extra fields day, role, forecast come from record-list.md and sc01-hypotheses.json.",
  "sc02 is an unpublished idea grid (no recorded or published pieces).",
  "History numbers are lifetime cumulative reads. Read times are estimates: Nov 27 Studio snapshot 'evening Pacific' -> 20:00 PT; Nov 14 exports -> 20:00 PT; TikTok Nov 16 detail -> 15:08 PT (file time); Nov 20 detail -> 20:00 PT.",
  "Publish times: Live06 clips Nov 15-30 are 08:00 PT from release-state.json. Nov 2-14 and Oct posts have a date only; their readAgeH assumes 08:00 PT.",
  "obs follow the glossary rule (first read at or after the Check-in age), so most obs.24h are really reads at 60-300h and many obs.7d are at 9-25 days; check readAgeH. Only the 13 YouTube first-24h views (youtube-first24-views.json, 08:00-08:00 window) are true 24h reads. No exact TikTok 24h views exist (tiktok-view-coverage.json).",
  "TikTok saves, follows, completion, fyShare, avgWatchS exist for only 4 posts (Nov 16/20 reads, performance-data.json). TikTok shares only where an export row exists. YouTube likes, shares, follows (subscribers gained) and avgWatchS come only from the Nov 14 lifetime export; the Nov 27 snapshot has views and comments only.",
  "Pieces are paired across TikTok/YouTube only where release-state.json links them by slug (Live06, Nov 15-30); otherwise one Piece per Post with id '<platform>-<postId>'.",
  "kind 'announcement' = TikTok Studio Announcement rows; kind 'video' = YouTube Videos tab (16:9). Three short YouTube posts that look like stream announcements (KyIoI5NOQWA, m4LZoGpXQ7w, aCYDN68eSH8) are not marked.",
  "Three non-batch clips scheduled Nov 28-30 08:00 PT (s16, r3, s13) are included with no reads. TikTok older hits (Oct 2025-Mar 2026, 365d export) are left out of history. No Instagram history exists in any source.",
  "Checkout daily = Vercel calendar-day unique visitors to / for Nov 23-27 (raw API files); owner/QA visits are included and Nov 23 includes livestream-driven traffic. Daily uniques sum to 62 and can't be added up exactly. Nov 28-30 per-day counts were not captured; the Nov 23-28 window read (Nov 28 partial) is 64 visitors (checkout-goal.json). floorPerDay 50 comes from the brief, not a source file.",
  "Packaging: the two 16:9 mids use all-surface impressions/CTR and Home impressions for Oct 31-Nov 27 (youtube-ctr-by-format.json), with avdS = watch hours x 3600 / views for Oct 30-Nov 26 (derived). Long-form videos use lifetime-to-Nov-14 impressions, CTR and AVD. Shorts packaging is the Oct 30-Nov 26 export (avdS derived); 4 Shorts also have Home impressions.",
  "Channel-level Readout 2026-11-27 (performance-data.json performance_readout): 'Attention is growing. The next question is how to turn more of it into offer visits.'"
 ]
};
