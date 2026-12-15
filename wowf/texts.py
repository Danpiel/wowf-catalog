"""The texts of the HTML pages, in every language of the WoW game client: T for the catalog pages and the program's
page (/app, the keys app_*), AI for /ai.

Keep the HTML tags and the {placeholders} as they are. "date" is the date's form ({d} {m} {y}), "months" the month
names in it, "decimal" the decimal separator. Change every language together; the tests fail when one lacks a key."""

FLAVORS = {"forever": "WoW Forever", "retail": "Retail", "classic": "Classic Era", "mists": "Mists Classic",
           "cata": "Cataclysm Classic", "wrath": "Wrath Classic", "tbc": "TBC Classic"}

T = {
    "en": {
        "lang_name": "English",
        "lang_label": "Language",
        "title": "Forever Addons",
        "hero": "Addons for WoW Forever, from every author",
        "tagline": "Addons and libraries for World of Warcraft: Forever in one catalog, open to every author. "
                   "Download them here, or install them in one click and keep them updated with the Forever Addons app.",
        "addons": "Addons",
        "libraries": "Libraries",
        "libraries_intro": "LibStub libraries with WoW Forever's own data, for any addon. Their data is rebuilt "
                           "three times a day.",
        "download": "Download",
        "install_in_fa": "Install in Forever Addons",
        "details": "Details",
        "version": "Version",
        "released": "Released",
        "licence": "Licence",
        "author": "Author",
        "game": "Game",
        "no_release": "No release yet",
        "filter": "Filter addons",
        "nothing": "Nothing matches.",
        "fa_text": "Forever Addons is a free Windows program that installs addons from this catalog, CurseForge, "
                   "Wago, WoWInterface and GitHub, and keeps them updated.",
        "fa_btn": "Get Forever Addons",
        "ai_title": "For AI agents",
        "ai_teaser": "AI agents and assistants may use everything here freely. Connect them to the catalog's MCP "
                     "server, or let them read llms.txt.",
        "ai_more": "How to connect",
        "install": "Install",
        "install_fa": 'With <a href="{fa}">Forever Addons</a>: install it by its GitHub address, <code>{github}</code>. '
                      'When the program is installed, the install button above opens it directly.',
        "install_zip": "By hand: unpack the zip into <code>World of Warcraft\\_forever_\\Interface\\AddOns</code> "
                       "(<code>_retail_</code> for Retail) and restart the game.",
        "install_src": "There is no release zip yet: take the code from GitHub.",
        "embed": "Use it in your addon",
        "embed_intro": "Embed it after LibStub, or let the BigWigs packager fetch its newest release:",
        "agents_note": "Its AGENTS.md tells AI agents what they need to use it.",
        "dataset": "The same data as JSON, for programs other than addons:",
        "whats_new": "What's new in {version}",
        "readme": "README",
        "fork_of": "A fork of {x}, with fixes.",
        "all": "All addons",
        "updated": "Catalog updated {date}",
        "footer": 'Made by <a href="{github}">Danpiel</a>. Open to every author: sign in with Battle.net to add your '
                  'addon. <a href="{source}">The site\'s source</a> is MIT.',
        "nav_app": "App",
        "nav_upload": "Add an addon",
        "nav_account": "Account",
        "website": "Website",
        "install_fa_wowf": 'With <a href="{fa}">Forever Addons</a>: the install button above opens the program right '
                           'on this addon. You can also search for it there by its name, <code>{name}</code>.',
        "embed_intro_zip": "Put it in your addon's Libs folder and load it after LibStub:",
        "decimal": ".",
        "app_title": "The addon manager for Windows",
        "app_pitch": "Finds, installs and updates World of Warcraft addons from every big site, in one window. "
                     "Made for WoW Forever.",
        "app_download": "Download for Windows",
        "app_size": "{mb} MB",
        "app_note": "Windows 10 and 11 · free · no administrator rights needed",
        "app_shot_alt": "The Forever Addons window during “Update all”: Books on map has just been updated and is "
                        "highlighted in green, CozyFire is downloading (63%), DungeonJournal is unpacking, both with a "
                        "progress bar; EllesmereUI waits in the queue, and the button says “Updated 1 of 4”",
        "app_f1_h": "One search, every site",
        "app_f1": "CurseForge, Wago, WoWInterface, GitHub and this catalog at once. An addon found on several sites "
                  "shows once, and you get the file made for your game client.",
        "app_f2_h": "Updates with backups",
        "app_f2": "It recognizes the addons you already have and updates them all with one button. The old folders "
                  "go to a backup first, and the addons' settings (WTF, SavedVariables) are never touched.",
        "app_f3_h": "From a link or a zip",
        "app_f3": "Paste an addon page's address into the search, click “Install in Forever Addons” on a site, or "
                  "drop a zip into the window: your antivirus checks the archive, and it is installed only when you "
                  "confirm.",
        "app_f4_h": "MCP for AI assistants",
        "app_f4": "While it runs, Claude Code and other AI assistants search, install and update addons through its "
                  "MCP server, with the same backups.",
        "app_end": "Free, with no account. The program tells you when a new version of it is out and updates itself "
                   "in one click.",
        "app_changes_ru": "The changelog is kept in Russian.",
        "app_mcp": 'While Forever Addons runs (with its window open or in the tray), it answers AI assistants on this '
                   'computer at <code>http://127.0.0.1:47616/mcp</code>. <b>Settings → MCP</b> shows the address and '
                   'the command with your token; for Claude Code:',
        "app_mcp_catalog": 'To find addons on this site, AI agents have <a href="{ai}">the catalog\'s own MCP '
                           'server</a>.',
        "app_sha": "Installer SHA-256:",
        "flavors": FLAVORS,
        "kind": {"addon": "Addon", "library": "Library"},
        "date": "{d} {m} {y}",
        "months": ["January", "February", "March", "April", "May", "June", "July", "August", "September",
                   "October", "November", "December"],
    },
    "ru": {
        "lang_name": "Русский",
        "lang_label": "Язык",
        "title": "Forever Addons",
        "hero": "Аддоны для WoW Forever от всех авторов",
        "tagline": "Аддоны и библиотеки для World of Warcraft: Forever в одном каталоге, открытом для всех авторов. "
                   "Скачивайте их здесь или ставьте в один щелчок и обновляйте в программе Forever Addons.",
        "addons": "Аддоны",
        "libraries": "Библиотеки",
        "libraries_intro": "Библиотеки LibStub с данными самой WoW Forever для любых аддонов. Их данные "
                           "пересобираются три раза в день.",
        "download": "Скачать",
        "install_in_fa": "Установить в Forever Addons",
        "details": "Подробнее",
        "version": "Версия",
        "released": "Выпущена",
        "licence": "Лицензия",
        "author": "Автор",
        "game": "Игра",
        "no_release": "Релиза пока нет",
        "filter": "Поиск по аддонам",
        "nothing": "Ничего не нашлось.",
        "fa_text": "Forever Addons — бесплатная программа для Windows: она ставит аддоны из этого каталога, "
                   "с CurseForge, Wago, WoWInterface и GitHub и следит за их обновлениями.",
        "fa_btn": "Скачать Forever Addons",
        "ai_title": "Для ИИ-агентов",
        "ai_teaser": "ИИ-агенты и ассистенты могут свободно пользоваться всем, что здесь есть. Подключите их "
                     "к MCP-серверу каталога или дайте им прочитать llms.txt.",
        "ai_more": "Как подключить",
        "install": "Установка",
        "install_fa": 'Через <a href="{fa}">Forever Addons</a>: установите по адресу на GitHub, <code>{github}</code>. '
                      'Если программа установлена, кнопка установки выше открывает её сразу.',
        "install_zip": "Вручную: распакуйте zip в <code>World of Warcraft\\_forever_\\Interface\\AddOns</code> "
                       "(для Retail — в <code>_retail_</code>) и перезапустите игру.",
        "install_src": "Готового zip пока нет: код можно взять на GitHub.",
        "embed": "Как встроить в свой аддон",
        "embed_intro": "Подключите её после LibStub или дайте упаковщику BigWigs скачать её последний выпуск:",
        "agents_note": "Её AGENTS.md рассказывает ИИ-агентам всё, что нужно, чтобы ею пользоваться.",
        "dataset": "Те же данные в JSON, для программ, которые не аддоны:",
        "whats_new": "Что нового в {version}",
        "readme": "README",
        "fork_of": "Форк {x} с исправлениями.",
        "all": "Все аддоны",
        "updated": "Каталог обновлён {date}",
        "footer": 'Сделал <a href="{github}">Danpiel</a>. Каталог открыт для всех авторов: войдите через Battle.net '
                  'и добавьте свой аддон. <a href="{source}">Код сайта</a> под лицензией MIT.',
        "nav_app": "Программа",
        "nav_upload": "Добавить аддон",
        "nav_account": "Аккаунт",
        "website": "Сайт",
        "install_fa_wowf": 'Через <a href="{fa}">Forever Addons</a>: кнопка установки выше открывает программу сразу '
                           'на этом аддоне. Его можно найти в ней и по имени, <code>{name}</code>.',
        "embed_intro_zip": "Положите её в папку Libs своего аддона и подключите после LibStub:",
        "decimal": ",",
        "app_title": "Менеджер аддонов для Windows",
        "app_pitch": "Ищет, ставит и обновляет аддоны World of Warcraft со всех крупных сайтов в одном окне. "
                     "Сделан для WoW Forever.",
        "app_download": "Скачать для Windows",
        "app_size": "{mb} МБ",
        "app_note": "Windows 10 и 11 · бесплатно · без прав администратора",
        "app_shot_alt": "Окно Forever Addons во время «Обновить все»: Books on map только что обновлён и подсвечен "
                        "зелёным, CozyFire скачивается (63%), DungeonJournal распаковывается, у обоих полоса "
                        "прогресса; EllesmereUI ждёт в очереди, на кнопке «Обновлено 1 из 4»",
        "app_f1_h": "Один поиск по всем сайтам",
        "app_f1": "CurseForge, Wago, WoWInterface, GitHub и этот каталог сразу. Аддон с нескольких сайтов "
                  "показывается один раз, а файл берётся тот, что подходит вашему клиенту игры.",
        "app_f2_h": "Обновления с бэкапом",
        "app_f2": "Сама узнаёт уже установленные аддоны и обновляет все одной кнопкой. Старые папки сначала уходят "
                  "в бэкап, а настройки аддонов (WTF, SavedVariables) не трогаются.",
        "app_f3_h": "По ссылке или из zip",
        "app_f3": "Вставьте в поиск адрес страницы аддона, нажмите «Установить в Forever Addons» на сайте или "
                  "перетащите zip в окно: архив проверит антивирус, а поставится он только после подтверждения.",
        "app_f4_h": "MCP для ИИ-ассистентов",
        "app_f4": "Пока программа запущена, Claude Code и другие ИИ-ассистенты ищут, ставят и обновляют аддоны через "
                  "её MCP-сервер, с теми же бэкапами.",
        "app_end": "Бесплатно и без регистрации. Программа сама сообщает о своих новых версиях и обновляется одним "
                   "щелчком.",
        "app_changes_ru": "Список изменений ведётся на русском.",
        "app_mcp": 'Пока Forever Addons запущена (окно открыто или она в трее), она отвечает ИИ-ассистентам на этом '
                   'компьютере по адресу <code>http://127.0.0.1:47616/mcp</code>. <b>Настройки → MCP</b> показывают '
                   'адрес и команду с вашим токеном; для Claude Code:',
        "app_mcp_catalog": 'Искать аддоны на этом сайте ИИ-агентам помогает <a href="{ai}">собственный MCP-сервер '
                           'каталога</a>.',
        "app_sha": "SHA-256 установщика:",
        "flavors": FLAVORS,
        "kind": {"addon": "Аддон", "library": "Библиотека"},
        "date": "{d} {m} {y}",
        "months": ["января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября",
                   "октября", "ноября", "декабря"],
    },
    "de": {
        "lang_name": "Deutsch",
        "lang_label": "Sprache",
        "title": "Forever Addons",
        "hero": "Addons für WoW Forever, von allen Autoren",
        "tagline": "Addons und Bibliotheken für World of Warcraft: Forever in einem Katalog, der allen Autoren "
                   "offensteht. Lade sie hier herunter oder installiere sie mit einem Klick und halte sie mit dem "
                   "Programm Forever Addons aktuell.",
        "addons": "Addons",
        "libraries": "Bibliotheken",
        "libraries_intro": "LibStub-Bibliotheken mit den eigenen Daten von WoW Forever, für jedes Addon. Ihre Daten "
                           "werden dreimal täglich neu erzeugt.",
        "download": "Herunterladen",
        "install_in_fa": "In Forever Addons installieren",
        "details": "Details",
        "version": "Version",
        "released": "Veröffentlicht",
        "licence": "Lizenz",
        "author": "Autor",
        "game": "Spiel",
        "no_release": "Noch keine Version",
        "filter": "Addons filtern",
        "nothing": "Nichts gefunden.",
        "fa_text": "Forever Addons ist ein kostenloses Windows-Programm, das Addons aus diesem Katalog, von "
                   "CurseForge, Wago, WoWInterface und GitHub installiert und aktuell hält.",
        "fa_btn": "Forever Addons holen",
        "ai_title": "Für KI-Agenten",
        "ai_teaser": "KI-Agenten und Assistenten dürfen alles hier frei nutzen. Verbinde sie mit dem MCP-Server "
                     "des Katalogs oder lass sie die llms.txt lesen.",
        "ai_more": "So verbindest du sie",
        "install": "Installation",
        "install_fa": 'Mit <a href="{fa}">Forever Addons</a>: installiere es über seine GitHub-Adresse, '
                      '<code>{github}</code>. Ist das Programm installiert, öffnet es der Installationsknopf oben '
                      'direkt.',
        "install_zip": "Von Hand: Entpacke die ZIP-Datei nach <code>World of Warcraft\\_forever_\\Interface\\AddOns</code> "
                       "(für Retail nach <code>_retail_</code>) und starte das Spiel neu.",
        "install_src": "Es gibt noch keine ZIP-Datei: Hol dir den Code von GitHub.",
        "embed": "In deinem Addon verwenden",
        "embed_intro": "Binde sie nach LibStub ein oder lass den BigWigs-Packager ihre neueste Version holen:",
        "agents_note": "Ihre AGENTS.md sagt KI-Agenten, was sie zur Nutzung brauchen.",
        "dataset": "Dieselben Daten als JSON, für Programme, die keine Addons sind:",
        "whats_new": "Neu in {version}",
        "readme": "README",
        "fork_of": "Ein Fork von {x}, mit Korrekturen.",
        "all": "Alle Addons",
        "updated": "Katalog aktualisiert am {date}",
        "footer": 'Von <a href="{github}">Danpiel</a>. Offen für alle Autoren: Melde dich mit Battle.net an und füge '
                  'dein Addon hinzu. <a href="{source}">Der Quellcode der Seite</a> steht unter der MIT-Lizenz.',
        "nav_app": "Programm",
        "nav_upload": "Addon hinzufügen",
        "nav_account": "Konto",
        "website": "Website",
        "install_fa_wowf": 'Mit <a href="{fa}">Forever Addons</a>: Der Installationsknopf oben öffnet das Programm '
                           'direkt bei diesem Addon. Du findest es dort auch über seinen Namen, <code>{name}</code>.',
        "embed_intro_zip": "Lege sie in den Libs-Ordner deines Addons und lade sie nach LibStub:",
        "decimal": ",",
        "app_title": "Der Addon-Manager für Windows",
        "app_pitch": "Sucht, installiert und aktualisiert World-of-Warcraft-Addons von allen großen Seiten in einem "
                     "Fenster. Gemacht für WoW Forever.",
        "app_download": "Für Windows herunterladen",
        "app_size": "{mb} MB",
        "app_note": "Windows 10 und 11 · kostenlos · ohne Administratorrechte",
        "app_shot_alt": "Das Fenster von Forever Addons bei „Alle aktualisieren“: Books on map wurde gerade "
                        "aktualisiert und ist grün hervorgehoben, CozyFire wird heruntergeladen (63 %), DungeonJournal "
                        "wird entpackt, beide mit Fortschrittsbalken; EllesmereUI wartet in der Warteschlange, auf der "
                        "Schaltfläche steht „1 von 4 aktualisiert“",
        "app_f1_h": "Eine Suche, alle Seiten",
        "app_f1": "CurseForge, Wago, WoWInterface, GitHub und dieser Katalog auf einmal. Ein Addon von mehreren Seiten "
                  "erscheint nur einmal, und du bekommst die Datei, die zu deinem Spielclient passt.",
        "app_f2_h": "Updates mit Backup",
        "app_f2": "Es erkennt die Addons, die du schon hast, und aktualisiert alle mit einem Knopf. Die alten Ordner "
                  "kommen zuerst ins Backup, und die Einstellungen der Addons (WTF, SavedVariables) bleiben unberührt.",
        "app_f3_h": "Per Link oder ZIP",
        "app_f3": "Füge die Adresse einer Addon-Seite in die Suche ein, klicke auf einer Seite auf „In Forever Addons "
                  "installieren“ oder zieh eine ZIP-Datei ins Fenster: Dein Virenschutz prüft das Archiv, und "
                  "installiert wird erst nach deiner Bestätigung.",
        "app_f4_h": "MCP für KI-Assistenten",
        "app_f4": "Solange es läuft, suchen, installieren und aktualisieren Claude Code und andere KI-Assistenten "
                  "Addons über seinen MCP-Server, mit denselben Backups.",
        "app_end": "Kostenlos und ohne Konto. Das Programm meldet seine neuen Versionen selbst und aktualisiert sich "
                   "mit einem Klick.",
        "app_changes_ru": "Das Änderungsprotokoll wird auf Russisch geführt.",
        "app_mcp": 'Solange Forever Addons läuft (mit offenem Fenster oder im Infobereich), antwortet es '
                   'KI-Assistenten auf diesem Computer unter <code>http://127.0.0.1:47616/mcp</code>. '
                   '<b>Einstellungen → MCP</b> zeigt die Adresse und den Befehl mit deinem Token; für Claude Code:',
        "app_mcp_catalog": 'Um Addons auf dieser Seite zu finden, haben KI-Agenten <a href="{ai}">den eigenen '
                           'MCP-Server des Katalogs</a>.',
        "app_sha": "SHA-256 des Installationsprogramms:",
        "flavors": FLAVORS,
        "kind": {"addon": "Addon", "library": "Bibliothek"},
        "date": "{d}. {m} {y}",
        "months": ["Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September",
                   "Oktober", "November", "Dezember"],
    },
    "fr": {
        "lang_name": "Français",
        "lang_label": "Langue",
        "title": "Forever Addons",
        "hero": "Des addons pour WoW Forever, de tous les auteurs",
        "tagline": "Les addons et bibliothèques de World of Warcraft: Forever dans un seul catalogue, ouvert à tous "
                   "les auteurs. Téléchargez-les ici, ou installez-les en un clic et gardez-les à jour avec le "
                   "programme Forever Addons.",
        "addons": "Addons",
        "libraries": "Bibliothèques",
        "libraries_intro": "Des bibliothèques LibStub avec les données propres à WoW Forever, pour n'importe quel "
                           "addon. Leurs données sont régénérées trois fois par jour.",
        "download": "Télécharger",
        "install_in_fa": "Installer dans Forever Addons",
        "details": "Détails",
        "version": "Version",
        "released": "Sortie",
        "licence": "Licence",
        "author": "Auteur",
        "game": "Jeu",
        "no_release": "Pas encore de version",
        "filter": "Filtrer les addons",
        "nothing": "Aucun résultat.",
        "fa_text": "Forever Addons est un programme Windows gratuit qui installe les addons de ce catalogue, de "
                   "CurseForge, Wago, WoWInterface et GitHub, et les tient à jour.",
        "fa_btn": "Obtenir Forever Addons",
        "ai_title": "Pour les agents IA",
        "ai_teaser": "Les agents IA et les assistants peuvent tout utiliser ici librement. Connectez-les au "
                     "serveur MCP du catalogue, ou laissez-les lire llms.txt.",
        "ai_more": "Comment se connecter",
        "install": "Installation",
        "install_fa": 'Avec <a href="{fa}">Forever Addons</a> : installez-le grâce à son adresse GitHub, '
                      '<code>{github}</code>. Quand le programme est installé, le bouton d\'installation ci-dessus '
                      'l\'ouvre directement.',
        "install_zip": "À la main : décompressez le zip dans <code>World of Warcraft\\_forever_\\Interface\\AddOns</code> "
                       "(<code>_retail_</code> pour Retail) et relancez le jeu.",
        "install_src": "Il n'y a pas encore de zip : récupérez le code sur GitHub.",
        "embed": "L'utiliser dans votre addon",
        "embed_intro": "Intégrez-la après LibStub, ou laissez le packager BigWigs récupérer sa dernière version :",
        "agents_note": "Son AGENTS.md indique aux agents IA ce dont ils ont besoin pour l'utiliser.",
        "dataset": "Les mêmes données en JSON, pour les programmes autres que des addons :",
        "whats_new": "Nouveautés de {version}",
        "readme": "README",
        "fork_of": "Un fork de {x}, avec des corrections.",
        "all": "Tous les addons",
        "updated": "Catalogue mis à jour le {date}",
        "footer": 'Créé par <a href="{github}">Danpiel</a>. Ouvert à tous les auteurs : connectez-vous avec '
                  'Battle.net pour ajouter votre addon. <a href="{source}">Le code source du site</a> est sous '
                  'licence MIT.',
        "nav_app": "Logiciel",
        "nav_upload": "Ajouter un addon",
        "nav_account": "Compte",
        "website": "Site web",
        "install_fa_wowf": 'Avec <a href="{fa}">Forever Addons</a> : le bouton d\'installation ci-dessus ouvre le '
                           'programme directement sur cet addon. Vous pouvez aussi l\'y chercher par son nom, '
                           '<code>{name}</code>.',
        "embed_intro_zip": "Placez-la dans le dossier Libs de votre addon et chargez-la après LibStub :",
        "decimal": ",",
        "app_title": "Le gestionnaire d'addons pour Windows",
        "app_pitch": "Recherche, installe et met à jour les addons World of Warcraft de tous les grands sites, dans "
                     "une seule fenêtre. Conçu pour WoW Forever.",
        "app_download": "Télécharger pour Windows",
        "app_size": "{mb} Mo",
        "app_note": "Windows 10 et 11 · gratuit · sans droits d’administrateur",
        "app_shot_alt": "La fenêtre de Forever Addons pendant « Tout mettre à jour » : Books on map vient d’être mis "
                        "à jour et est surligné en vert, CozyFire est en cours de téléchargement (63 %), DungeonJournal "
                        "est en cours de décompression, tous deux avec une barre de progression ; EllesmereUI attend "
                        "dans la file, et le bouton indique « Mis à jour : 1 sur 4 »",
        "app_f1_h": "Une recherche, tous les sites",
        "app_f1": "CurseForge, Wago, WoWInterface, GitHub et ce catalogue à la fois. Un addon présent sur plusieurs "
                  "sites n'apparaît qu'une fois, et vous obtenez le fichier fait pour votre client de jeu.",
        "app_f2_h": "Des mises à jour avec sauvegarde",
        "app_f2": "Il reconnaît les addons que vous avez déjà et les met tous à jour d'un seul bouton. Les anciens "
                  "dossiers partent d'abord en sauvegarde, et les réglages des addons (WTF, SavedVariables) ne sont "
                  "jamais touchés.",
        "app_f3_h": "Par un lien ou un zip",
        "app_f3": "Collez l'adresse d'une page d'addon dans la recherche, cliquez sur « Installer dans Forever "
                  "Addons » sur un site, ou déposez un zip dans la fenêtre : votre antivirus analyse l'archive, et "
                  "elle n'est installée qu'après votre confirmation.",
        "app_f4_h": "MCP pour les assistants IA",
        "app_f4": "Tant qu'il tourne, Claude Code et les autres assistants IA cherchent, installent et mettent à jour "
                  "des addons via son serveur MCP, avec les mêmes sauvegardes.",
        "app_end": "Gratuit et sans compte. Le programme signale lui-même ses nouvelles versions et se met à jour en "
                   "un clic.",
        "app_changes_ru": "Le journal des modifications est tenu en russe.",
        "app_mcp": 'Tant que Forever Addons tourne (fenêtre ouverte ou dans la zone de notification), il répond aux '
                   'assistants IA de cet ordinateur à l\'adresse <code>http://127.0.0.1:47616/mcp</code>. '
                   '<b>Paramètres → MCP</b> affiche l\'adresse et la commande avec votre jeton ; pour Claude Code :',
        "app_mcp_catalog": 'Pour trouver des addons sur ce site, les agents IA ont <a href="{ai}">le serveur MCP du '
                           'catalogue</a>.',
        "app_sha": "SHA-256 du programme d’installation :",
        "flavors": FLAVORS,
        "kind": {"addon": "Addon", "library": "Bibliothèque"},
        "date": "{d} {m} {y}",
        "months": ["janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre",
                   "octobre", "novembre", "décembre"],
    },
    "es": {
        "lang_name": "Español",
        "lang_label": "Idioma",
        "title": "Forever Addons",
        "hero": "Addons para WoW Forever, de todos los autores",
        "tagline": "Addons y bibliotecas para World of Warcraft: Forever en un solo catálogo, abierto a todos los "
                   "autores. Descárgalos aquí, o instálalos con un clic y mantenlos al día con el programa Forever "
                   "Addons.",
        "addons": "Addons",
        "libraries": "Bibliotecas",
        "libraries_intro": "Bibliotecas LibStub con los datos propios de WoW Forever, para cualquier addon. Sus "
                           "datos se regeneran tres veces al día.",
        "download": "Descargar",
        "install_in_fa": "Instalar en Forever Addons",
        "details": "Detalles",
        "version": "Versión",
        "released": "Publicada",
        "licence": "Licencia",
        "author": "Autor",
        "game": "Juego",
        "no_release": "Aún no hay versión",
        "filter": "Filtrar addons",
        "nothing": "No hay resultados.",
        "fa_text": "Forever Addons es un programa gratuito para Windows que instala addons de este catálogo, de "
                   "CurseForge, Wago, WoWInterface y GitHub, y los mantiene actualizados.",
        "fa_btn": "Obtener Forever Addons",
        "ai_title": "Para agentes de IA",
        "ai_teaser": "Los agentes y asistentes de IA pueden usar todo lo de aquí libremente. Conéctalos al "
                     "servidor MCP del catálogo o deja que lean llms.txt.",
        "ai_more": "Cómo conectarlos",
        "install": "Instalación",
        "install_fa": 'Con <a href="{fa}">Forever Addons</a>: instálalo con su dirección de GitHub, '
                      '<code>{github}</code>. Si el programa está instalado, el botón de instalación de arriba '
                      'lo abre directamente.',
        "install_zip": "A mano: descomprime el zip en <code>World of Warcraft\\_forever_\\Interface\\AddOns</code> "
                       "(<code>_retail_</code> para Retail) y reinicia el juego.",
        "install_src": "Todavía no hay zip: toma el código de GitHub.",
        "embed": "Úsala en tu addon",
        "embed_intro": "Intégrala después de LibStub o deja que el empaquetador de BigWigs descargue su última versión:",
        "agents_note": "Su AGENTS.md cuenta a los agentes de IA lo que necesitan para usarla.",
        "dataset": "Los mismos datos en JSON, para programas que no son addons:",
        "whats_new": "Novedades de {version}",
        "readme": "README",
        "fork_of": "Una bifurcación de {x}, con correcciones.",
        "all": "Todos los addons",
        "updated": "Catálogo actualizado el {date}",
        "footer": 'Hecho por <a href="{github}">Danpiel</a>. Abierto a todos los autores: inicia sesión con '
                  'Battle.net para añadir tu addon. <a href="{source}">El código del sitio</a> es MIT.',
        "nav_app": "Programa",
        "nav_upload": "Añadir un addon",
        "nav_account": "Cuenta",
        "website": "Sitio web",
        "install_fa_wowf": 'Con <a href="{fa}">Forever Addons</a>: el botón de instalación de arriba abre el programa '
                           'directamente en este addon. También puedes buscarlo allí por su nombre, '
                           '<code>{name}</code>.',
        "embed_intro_zip": "Ponla en la carpeta Libs de tu addon y cárgala después de LibStub:",
        "decimal": ",",
        "app_title": "El gestor de addons para Windows",
        "app_pitch": "Busca, instala y actualiza addons de World of Warcraft de todos los grandes sitios en una sola "
                     "ventana. Hecho para WoW Forever.",
        "app_download": "Descargar para Windows",
        "app_size": "{mb} MB",
        "app_note": "Windows 10 y 11 · gratis · sin permisos de administrador",
        "app_shot_alt": "La ventana de Forever Addons durante «Actualizar todo»: Books on map se acaba de actualizar "
                        "y está resaltado en verde, CozyFire se está descargando (63 %), DungeonJournal se está "
                        "descomprimiendo, ambos con barra de progreso; EllesmereUI espera en la cola y el botón dice "
                        "«Actualizados 1 de 4»",
        "app_f1_h": "Una búsqueda, todos los sitios",
        "app_f1": "CurseForge, Wago, WoWInterface, GitHub y este catálogo a la vez. Un addon que está en varios sitios "
                  "aparece una sola vez, y recibes el archivo hecho para tu cliente del juego.",
        "app_f2_h": "Actualizaciones con copia de seguridad",
        "app_f2": "Reconoce los addons que ya tienes y los actualiza todos con un botón. Las carpetas antiguas van "
                  "primero a una copia de seguridad, y los ajustes de los addons (WTF, SavedVariables) nunca se tocan.",
        "app_f3_h": "Desde un enlace o un zip",
        "app_f3": "Pega en la búsqueda la dirección de la página de un addon, pulsa «Instalar en Forever Addons» en "
                  "un sitio o arrastra un zip a la ventana: tu antivirus revisa el archivo, y solo se instala cuando "
                  "lo confirmas.",
        "app_f4_h": "MCP para asistentes de IA",
        "app_f4": "Mientras está abierto, Claude Code y otros asistentes de IA buscan, instalan y actualizan addons a "
                  "través de su servidor MCP, con las mismas copias de seguridad.",
        "app_end": "Gratis y sin cuenta. El programa avisa de sus nuevas versiones y se actualiza con un clic.",
        "app_changes_ru": "El registro de cambios se escribe en ruso.",
        "app_mcp": 'Mientras Forever Addons está en marcha (con la ventana abierta o en el área de notificación), '
                   'responde a los asistentes de IA de este equipo en <code>http://127.0.0.1:47616/mcp</code>. '
                   '<b>Configuración → MCP</b> muestra la dirección y el comando con tu token; para Claude Code:',
        "app_mcp_catalog": 'Para encontrar addons en este sitio, los agentes de IA tienen <a href="{ai}">el servidor '
                           'MCP del catálogo</a>.',
        "app_sha": "SHA-256 del instalador:",
        "flavors": FLAVORS,
        "kind": {"addon": "Addon", "library": "Biblioteca"},
        "date": "{d} de {m} de {y}",
        "months": ["enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre",
                   "octubre", "noviembre", "diciembre"],
    },
    "it": {
        "lang_name": "Italiano",
        "lang_label": "Lingua",
        "title": "Forever Addons",
        "hero": "Addon per WoW Forever, da tutti gli autori",
        "tagline": "Addon e librerie per World of Warcraft: Forever in un unico catalogo, aperto a tutti gli autori. "
                   "Scaricali qui, oppure installali con un clic e tienili aggiornati con il programma Forever Addons.",
        "addons": "Addon",
        "libraries": "Librerie",
        "libraries_intro": "Librerie LibStub con i dati propri di WoW Forever, per qualsiasi addon. I loro dati "
                           "vengono rigenerati tre volte al giorno.",
        "download": "Scarica",
        "install_in_fa": "Installa in Forever Addons",
        "details": "Dettagli",
        "version": "Versione",
        "released": "Rilasciata",
        "licence": "Licenza",
        "author": "Autore",
        "game": "Gioco",
        "no_release": "Ancora nessuna versione",
        "filter": "Filtra gli addon",
        "nothing": "Nessun risultato.",
        "fa_text": "Forever Addons è un programma gratuito per Windows che installa gli addon da questo catalogo, da "
                   "CurseForge, Wago, WoWInterface e GitHub, e li tiene aggiornati.",
        "fa_btn": "Ottieni Forever Addons",
        "ai_title": "Per gli agenti IA",
        "ai_teaser": "Gli agenti IA e gli assistenti possono usare liberamente tutto quello che c'è qui. "
                     "Collegali al server MCP del catalogo oppure lascia che leggano llms.txt.",
        "ai_more": "Come collegarli",
        "install": "Installazione",
        "install_fa": 'Con <a href="{fa}">Forever Addons</a>: installalo dal suo indirizzo GitHub, '
                      '<code>{github}</code>. Se il programma è installato, il pulsante di installazione qui sopra '
                      'lo apre direttamente.',
        "install_zip": "A mano: estrai lo zip in <code>World of Warcraft\\_forever_\\Interface\\AddOns</code> "
                       "(<code>_retail_</code> per Retail) e riavvia il gioco.",
        "install_src": "Non c'è ancora uno zip: prendi il codice da GitHub.",
        "embed": "Usala nel tuo addon",
        "embed_intro": "Includila dopo LibStub oppure lascia che il packager di BigWigs scarichi la sua ultima versione:",
        "agents_note": "Il suo AGENTS.md spiega agli agenti IA tutto ciò che serve per usarla.",
        "dataset": "Gli stessi dati in JSON, per programmi che non sono addon:",
        "whats_new": "Novità di {version}",
        "readme": "README",
        "fork_of": "Un fork di {x}, con correzioni.",
        "all": "Tutti gli addon",
        "updated": "Catalogo aggiornato il {date}",
        "footer": 'Creato da <a href="{github}">Danpiel</a>. Aperto a tutti gli autori: accedi con Battle.net per '
                  'aggiungere il tuo addon. <a href="{source}">Il codice del sito</a> è MIT.',
        "nav_app": "Programma",
        "nav_upload": "Aggiungi un addon",
        "nav_account": "Account",
        "website": "Sito web",
        "install_fa_wowf": 'Con <a href="{fa}">Forever Addons</a>: il pulsante di installazione qui sopra apre il '
                           'programma direttamente su questo addon. Puoi anche cercarlo lì per nome, '
                           '<code>{name}</code>.',
        "embed_intro_zip": "Mettila nella cartella Libs del tuo addon e caricala dopo LibStub:",
        "decimal": ",",
        "app_title": "Il gestore di addon per Windows",
        "app_pitch": "Cerca, installa e aggiorna gli addon di World of Warcraft da tutti i grandi siti, in un'unica "
                     "finestra. Fatto per WoW Forever.",
        "app_download": "Scarica per Windows",
        "app_size": "{mb} MB",
        "app_note": "Windows 10 e 11 · gratuito · senza diritti di amministratore",
        "app_shot_alt": "La finestra di Forever Addons durante «Aggiorna tutto»: Books on map è appena stato "
                        "aggiornato ed è evidenziato in verde, CozyFire è in download (63%), DungeonJournal è in "
                        "estrazione, entrambi con la barra di avanzamento; EllesmereUI attende in coda e il pulsante "
                        "dice «Aggiornati 1 di 4»",
        "app_f1_h": "Una ricerca, tutti i siti",
        "app_f1": "CurseForge, Wago, WoWInterface, GitHub e questo catalogo insieme. Un addon presente su più siti "
                  "compare una volta sola, e ottieni il file fatto per il tuo client di gioco.",
        "app_f2_h": "Aggiornamenti con backup",
        "app_f2": "Riconosce gli addon che hai già e li aggiorna tutti con un pulsante. Le vecchie cartelle finiscono "
                  "prima in un backup, e le impostazioni degli addon (WTF, SavedVariables) non vengono mai toccate.",
        "app_f3_h": "Da un link o da uno zip",
        "app_f3": "Incolla nella ricerca l'indirizzo della pagina di un addon, premi «Installa in Forever Addons» su "
                  "un sito o trascina uno zip nella finestra: il tuo antivirus controlla l'archivio, che viene "
                  "installato solo dopo la tua conferma.",
        "app_f4_h": "MCP per assistenti IA",
        "app_f4": "Mentre è in esecuzione, Claude Code e altri assistenti IA cercano, installano e aggiornano gli "
                  "addon tramite il suo server MCP, con gli stessi backup.",
        "app_end": "Gratuito e senza account. Il programma ti avvisa delle sue nuove versioni e si aggiorna con un "
                   "clic.",
        "app_changes_ru": "L'elenco delle modifiche è tenuto in russo.",
        "app_mcp": 'Mentre Forever Addons è in esecuzione (con la finestra aperta o nell\'area di notifica), risponde '
                   'agli assistenti IA di questo computer all\'indirizzo <code>http://127.0.0.1:47616/mcp</code>. '
                   '<b>Impostazioni → MCP</b> mostra l\'indirizzo e il comando con il tuo token; per Claude Code:',
        "app_mcp_catalog": 'Per trovare addon su questo sito, gli agenti IA hanno <a href="{ai}">il server MCP del '
                           'catalogo</a>.',
        "app_sha": "SHA-256 del programma di installazione:",
        "flavors": FLAVORS,
        "kind": {"addon": "Addon", "library": "Libreria"},
        "date": "{d} {m} {y}",
        "months": ["gennaio", "febbraio", "marzo", "aprile", "maggio", "giugno", "luglio", "agosto", "settembre",
                   "ottobre", "novembre", "dicembre"],
    },
    "pt-br": {
        "lang_name": "Português (Brasil)",
        "lang_label": "Idioma",
        "title": "Forever Addons",
        "hero": "Addons para o WoW Forever, de todos os autores",
        "tagline": "Addons e bibliotecas para World of Warcraft: Forever em um só catálogo, aberto a todos os "
                   "autores. Baixe-os aqui, ou instale com um clique e mantenha-os atualizados com o programa Forever "
                   "Addons.",
        "addons": "Addons",
        "libraries": "Bibliotecas",
        "libraries_intro": "Bibliotecas LibStub com os dados próprios do WoW Forever, para qualquer addon. Os "
                           "dados delas são refeitos três vezes por dia.",
        "download": "Baixar",
        "install_in_fa": "Instalar no Forever Addons",
        "details": "Detalhes",
        "version": "Versão",
        "released": "Lançada",
        "licence": "Licença",
        "author": "Autor",
        "game": "Jogo",
        "no_release": "Ainda sem versão",
        "filter": "Filtrar addons",
        "nothing": "Nada encontrado.",
        "fa_text": "O Forever Addons é um programa gratuito para Windows que instala addons deste catálogo, do "
                   "CurseForge, Wago, WoWInterface e GitHub, e os mantém atualizados.",
        "fa_btn": "Baixar o Forever Addons",
        "ai_title": "Para agentes de IA",
        "ai_teaser": "Agentes e assistentes de IA podem usar tudo aqui livremente. Conecte-os ao servidor MCP "
                     "do catálogo ou deixe que leiam o llms.txt.",
        "ai_more": "Como conectar",
        "install": "Instalação",
        "install_fa": 'Com o <a href="{fa}">Forever Addons</a>: instale pelo endereço dele no GitHub, '
                      '<code>{github}</code>. Se o programa estiver instalado, o botão de instalação acima '
                      'o abre direto.',
        "install_zip": "Manualmente: extraia o zip em <code>World of Warcraft\\_forever_\\Interface\\AddOns</code> "
                       "(<code>_retail_</code> para o Retail) e reinicie o jogo.",
        "install_src": "Ainda não há um zip: pegue o código no GitHub.",
        "embed": "Use no seu addon",
        "embed_intro": "Inclua-a depois do LibStub ou deixe o empacotador do BigWigs baixar a versão mais recente dela:",
        "agents_note": "O AGENTS.md dela diz aos agentes de IA o que eles precisam para usá-la.",
        "dataset": "Os mesmos dados em JSON, para programas que não são addons:",
        "whats_new": "Novidades da versão {version}",
        "readme": "README",
        "fork_of": "Um fork de {x}, com correções.",
        "all": "Todos os addons",
        "updated": "Catálogo atualizado em {date}",
        "footer": 'Feito por <a href="{github}">Danpiel</a>. Aberto a todos os autores: entre com a Battle.net para '
                  'adicionar o seu addon. <a href="{source}">O código do site</a> é MIT.',
        "nav_app": "Programa",
        "nav_upload": "Adicionar addon",
        "nav_account": "Conta",
        "website": "Site",
        "install_fa_wowf": 'Com o <a href="{fa}">Forever Addons</a>: o botão de instalação acima abre o programa '
                           'direto neste addon. Você também pode procurá-lo lá pelo nome, <code>{name}</code>.',
        "embed_intro_zip": "Coloque-a na pasta Libs do seu addon e carregue-a depois do LibStub:",
        "decimal": ",",
        "app_title": "O gerenciador de addons para Windows",
        "app_pitch": "Pesquisa, instala e atualiza addons de World of Warcraft de todos os grandes sites em uma só "
                     "janela. Feito para o WoW Forever.",
        "app_download": "Baixar para Windows",
        "app_size": "{mb} MB",
        "app_note": "Windows 10 e 11 · grátis · sem permissões de administrador",
        "app_shot_alt": "A janela do Forever Addons durante “Atualizar tudo”: Books on map acabou de ser atualizado "
                        "e está destacado em verde, CozyFire está sendo baixado (63%), DungeonJournal está sendo "
                        "descompactado, ambos com barra de progresso; EllesmereUI aguarda na fila, e o botão mostra "
                        "“1 de 4 atualizados”",
        "app_f1_h": "Uma busca, todos os sites",
        "app_f1": "CurseForge, Wago, WoWInterface, GitHub e este catálogo de uma vez. Um addon que está em vários "
                  "sites aparece uma só vez, e você recebe o arquivo feito para o seu cliente do jogo.",
        "app_f2_h": "Atualizações com backup",
        "app_f2": "Reconhece os addons que você já tem e atualiza todos com um botão. As pastas antigas vão primeiro "
                  "para um backup, e as configurações dos addons (WTF, SavedVariables) nunca são tocadas.",
        "app_f3_h": "Por link ou por zip",
        "app_f3": "Cole na busca o endereço da página de um addon, clique em “Instalar no Forever Addons” em um site "
                  "ou arraste um zip para a janela: o seu antivírus verifica o arquivo, e ele só é instalado depois "
                  "que você confirma.",
        "app_f4_h": "MCP para assistentes de IA",
        "app_f4": "Enquanto ele está aberto, o Claude Code e outros assistentes de IA pesquisam, instalam e atualizam "
                  "addons pelo servidor MCP dele, com os mesmos backups.",
        "app_end": "Grátis e sem conta. O programa avisa das próprias versões novas e se atualiza com um clique.",
        "app_changes_ru": "A lista de mudanças é mantida em russo.",
        "app_mcp": 'Enquanto o Forever Addons está aberto (com a janela visível ou na bandeja), ele responde aos '
                   'assistentes de IA deste computador em <code>http://127.0.0.1:47616/mcp</code>. '
                   '<b>Configurações → MCP</b> mostra o endereço e o comando com o seu token; para o Claude Code:',
        "app_mcp_catalog": 'Para encontrar addons neste site, os agentes de IA têm <a href="{ai}">o servidor MCP do '
                           'catálogo</a>.',
        "app_sha": "SHA-256 do instalador:",
        "flavors": FLAVORS,
        "kind": {"addon": "Addon", "library": "Biblioteca"},
        "date": "{d} de {m} de {y}",
        "months": ["janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro",
                   "outubro", "novembro", "dezembro"],
    },
    "ko": {
        "lang_name": "한국어",
        "lang_label": "언어",
        "title": "Forever Addons",
        "hero": "모든 제작자의 WoW Forever 애드온",
        "tagline": "월드 오브 워크래프트: Forever용 애드온과 라이브러리를 모든 제작자에게 열린 하나의 카탈로그에 "
                   "모았습니다. 여기서 내려받거나, Forever Addons 프로그램으로 클릭 한 번에 설치하고 최신 상태로 "
                   "유지하세요.",
        "addons": "애드온",
        "libraries": "라이브러리",
        "libraries_intro": "WoW Forever 자체 데이터를 담은 LibStub 라이브러리로, 어떤 애드온에서든 쓸 수 있습니다. "
                           "데이터는 하루 세 번 다시 만들어집니다.",
        "download": "다운로드",
        "install_in_fa": "Forever Addons에서 설치",
        "details": "자세히",
        "version": "버전",
        "released": "출시일",
        "licence": "라이선스",
        "author": "제작자",
        "game": "게임",
        "no_release": "아직 릴리스 없음",
        "filter": "애드온 검색",
        "nothing": "일치하는 항목이 없습니다.",
        "fa_text": "Forever Addons는 이 카탈로그와 CurseForge, Wago, WoWInterface, GitHub에서 애드온을 설치하고 "
                   "최신 상태로 유지해 주는 무료 Windows 프로그램입니다.",
        "fa_btn": "Forever Addons 받기",
        "ai_title": "AI 에이전트용",
        "ai_teaser": "AI 에이전트와 어시스턴트는 여기 있는 모든 것을 자유롭게 사용할 수 있습니다. 카탈로그의 MCP "
                     "서버에 연결하거나 llms.txt를 읽게 하세요.",
        "ai_more": "연결 방법",
        "install": "설치",
        "install_fa": '<a href="{fa}">Forever Addons</a>로 설치: GitHub 주소 <code>{github}</code>로 설치하세요. '
                      '프로그램이 설치되어 있다면 위의 설치 버튼이 바로 프로그램을 엽니다.',
        "install_zip": "직접 설치: zip 파일을 <code>World of Warcraft\\_forever_\\Interface\\AddOns</code> "
                       "(리테일은 <code>_retail_</code>)에 풀고 게임을 다시 시작하세요.",
        "install_src": "아직 릴리스 zip이 없습니다. GitHub에서 코드를 받으세요.",
        "embed": "내 애드온에서 사용하기",
        "embed_intro": "LibStub 다음에 포함하거나, BigWigs 패키저가 최신 릴리스를 가져오게 하세요.",
        "agents_note": "AGENTS.md에는 AI 에이전트가 이 라이브러리를 쓰는 데 필요한 내용이 담겨 있습니다.",
        "dataset": "같은 데이터를 JSON으로도 제공합니다. 애드온이 아닌 프로그램용입니다.",
        "whats_new": "{version} 변경 사항",
        "readme": "README",
        "fork_of": "{x}의 포크이며, 수정 사항이 포함되어 있습니다.",
        "all": "모든 애드온",
        "updated": "카탈로그 갱신: {date}",
        "footer": '만든 사람: <a href="{github}">Danpiel</a>. 모든 제작자에게 열려 있습니다. Battle.net으로 로그인해 '
                  '애드온을 추가하세요. <a href="{source}">사이트 소스 코드</a>는 MIT 라이선스입니다.',
        "nav_app": "프로그램",
        "nav_upload": "애드온 추가",
        "nav_account": "계정",
        "website": "웹사이트",
        "install_fa_wowf": '<a href="{fa}">Forever Addons</a>로 설치: 위의 설치 버튼을 누르면 프로그램이 이 애드온으로 '
                           '바로 열립니다. 프로그램 검색창에 이름(<code>{name}</code>)을 입력해도 됩니다.',
        "embed_intro_zip": "애드온의 Libs 폴더에 넣고 LibStub 다음에 불러오세요.",
        "decimal": ".",
        "app_title": "Windows용 애드온 관리자",
        "app_pitch": "주요 사이트의 World of Warcraft 애드온을 한 창에서 검색하고 설치하고 업데이트합니다. "
                     "WoW Forever를 위해 만들었습니다.",
        "app_download": "Windows용 다운로드",
        "app_size": "{mb} MB",
        "app_note": "Windows 10, 11 · 무료 · 관리자 권한 불필요",
        "app_shot_alt": "‘모두 업데이트’ 중인 Forever Addons 창: Books on map은 방금 업데이트되어 초록색으로 강조되어 "
                        "있고, CozyFire는 다운로드 중(63%), DungeonJournal은 압축 해제 중이며 둘 다 진행 막대가 "
                        "표시됩니다. EllesmereUI는 대기열에서 기다리고 있고, 버튼에는 ‘4개 중 1개 업데이트됨’이라고 "
                        "표시됩니다",
        "app_f1_h": "한 번의 검색, 모든 사이트",
        "app_f1": "CurseForge, Wago, WoWInterface, GitHub, 그리고 이 카탈로그를 한 번에 검색합니다. 여러 사이트에 "
                  "있는 애드온은 한 번만 보이고, 내 게임 클라이언트에 맞는 파일을 받습니다.",
        "app_f2_h": "백업과 함께 업데이트",
        "app_f2": "이미 설치된 애드온을 알아보고 버튼 하나로 모두 업데이트합니다. 이전 폴더는 먼저 백업되고, "
                  "애드온 설정(WTF, SavedVariables)은 건드리지 않습니다.",
        "app_f3_h": "링크나 zip으로 설치",
        "app_f3": "검색창에 애드온 페이지 주소를 붙여 넣거나, 사이트에서 ‘Forever Addons에서 설치’를 누르거나, zip "
                  "파일을 창에 끌어다 놓으세요. 압축 파일은 백신 프로그램이 검사하고, 확인한 뒤에만 설치됩니다.",
        "app_f4_h": "AI 어시스턴트용 MCP",
        "app_f4": "프로그램이 실행되는 동안 Claude Code 같은 AI 어시스턴트가 MCP 서버를 통해 애드온을 검색하고 "
                  "설치하고 업데이트합니다. 백업도 똑같이 만들어집니다.",
        "app_end": "무료이며 계정이 필요 없습니다. 새 버전이 나오면 프로그램이 알려 주고, 클릭 한 번으로 스스로 "
                   "업데이트합니다.",
        "app_changes_ru": "변경 내역은 러시아어로 작성됩니다.",
        "app_mcp": 'Forever Addons가 실행 중이면(창이 열려 있거나 트레이에 있을 때) 이 컴퓨터의 AI 어시스턴트에게 '
                   '<code>http://127.0.0.1:47616/mcp</code>에서 응답합니다. <b>설정 → MCP</b>에서 주소와 토큰이 '
                   '들어간 명령을 볼 수 있습니다. Claude Code용:',
        "app_mcp_catalog": '이 사이트에서 애드온을 찾을 때는 AI 에이전트가 <a href="{ai}">카탈로그 자체 MCP 서버</a>를 '
                           '쓸 수 있습니다.',
        "app_sha": "설치 프로그램 SHA-256:",
        "flavors": FLAVORS,
        "kind": {"addon": "애드온", "library": "라이브러리"},
        "date": "{y}년 {m} {d}일",
        "months": ["1월", "2월", "3월", "4월", "5월", "6월", "7월", "8월", "9월", "10월", "11월", "12월"],
    },
    "zh-cn": {
        "lang_name": "简体中文",
        "lang_label": "语言",
        "title": "Forever Addons",
        "hero": "来自所有作者的 WoW Forever 插件",
        "tagline": "魔兽世界：Forever 的插件和库汇集在一个目录里，向所有作者开放。可以在这里下载，也可以用 Forever Addons "
                   "程序一键安装并保持更新。",
        "addons": "插件",
        "libraries": "库",
        "libraries_intro": "带有 WoW Forever 自身数据的 LibStub 库，任何插件都能使用。库中的数据每天重新生成三次。",
        "download": "下载",
        "install_in_fa": "在 Forever Addons 中安装",
        "details": "详情",
        "version": "版本",
        "released": "发布日期",
        "licence": "许可证",
        "author": "作者",
        "game": "游戏",
        "no_release": "暂无发布版本",
        "filter": "搜索插件",
        "nothing": "没有匹配的结果。",
        "fa_text": "Forever Addons 是一款免费的 Windows 程序，可以从本目录、CurseForge、Wago、WoWInterface 和 GitHub "
                   "安装插件，并保持更新。",
        "fa_btn": "获取 Forever Addons",
        "ai_title": "面向 AI 代理",
        "ai_teaser": "AI 代理和助手可以自由使用这里的一切。请把它们连接到目录的 MCP 服务器，或者让它们阅读 llms.txt。",
        "ai_more": "如何连接",
        "install": "安装",
        "install_fa": '使用 <a href="{fa}">Forever Addons</a>：通过 GitHub 地址 <code>{github}</code> 安装。'
                      '如果已安装该程序，上方的安装按钮会直接打开它。',
        "install_zip": "手动安装：把 zip 解压到 <code>World of Warcraft\\_forever_\\Interface\\AddOns</code>"
                       "（正式服为 <code>_retail_</code>），然后重启游戏。",
        "install_src": "暂时还没有发布 zip：请从 GitHub 获取代码。",
        "embed": "在你的插件中使用",
        "embed_intro": "在 LibStub 之后引入它，或者让 BigWigs 打包器获取它的最新发布版本：",
        "agents_note": "它的 AGENTS.md 会告诉 AI 代理使用它所需的一切。",
        "dataset": "同样的数据也提供 JSON 格式，供插件以外的程序使用：",
        "whats_new": "{version} 更新内容",
        "readme": "README",
        "fork_of": "{x} 的分支，包含修复。",
        "all": "所有插件",
        "updated": "目录更新于 {date}",
        "footer": '作者 <a href="{github}">Danpiel</a>。目录向所有作者开放：用 Battle.net 登录即可添加你的插件。'
                  '<a href="{source}">网站源代码</a>采用 MIT 许可证。',
        "nav_app": "程序",
        "nav_upload": "添加插件",
        "nav_account": "账户",
        "website": "网站",
        "install_fa_wowf": '使用 <a href="{fa}">Forever Addons</a>：上方的安装按钮会直接在程序中打开这个插件。'
                           '也可以在程序中按名称 <code>{name}</code> 搜索它。',
        "embed_intro_zip": "把它放进你插件的 Libs 文件夹，并在 LibStub 之后加载：",
        "decimal": ".",
        "app_title": "Windows 插件管理器",
        "app_pitch": "在一个窗口里从各大网站搜索、安装和更新魔兽世界插件。为 WoW Forever 打造。",
        "app_download": "下载 Windows 版",
        "app_size": "{mb} MB",
        "app_note": "Windows 10 和 11 · 免费 · 无需管理员权限",
        "app_shot_alt": "Forever Addons 窗口正在“全部更新”：Books on map 刚刚更新完毕并以绿色高亮，CozyFire 正在下载"
                        "（63%），DungeonJournal 正在解压，两者都有进度条；EllesmereUI 在队列中等待，按钮上显示“已更新 1/4”",
        "app_f1_h": "一次搜索，所有网站",
        "app_f1": "同时搜索 CurseForge、Wago、WoWInterface、GitHub 和本目录。多个网站上的同一个插件只显示一次，"
                  "下载的是适合你游戏客户端的文件。",
        "app_f2_h": "更新前先备份",
        "app_f2": "自动识别已安装的插件，一个按钮全部更新。旧文件夹会先备份，插件设置（WTF、SavedVariables）不会被改动。",
        "app_f3_h": "通过链接或 zip 安装",
        "app_f3": "把插件页面的地址粘贴到搜索框，在网站上点击“在 Forever Addons 中安装”，或者把 zip 拖进窗口："
                  "压缩包会先经杀毒软件检查，确认后才会安装。",
        "app_f4_h": "面向 AI 助手的 MCP",
        "app_f4": "程序运行时，Claude Code 等 AI 助手可以通过它的 MCP 服务器搜索、安装和更新插件，同样会先备份。",
        "app_end": "免费，无需账号。程序会提示自己的新版本，点一下即可更新。",
        "app_changes_ru": "更新日志以俄语撰写。",
        "app_mcp": 'Forever Addons 运行时（窗口打开或在托盘中），会在 <code>http://127.0.0.1:47616/mcp</code> '
                   '回应这台电脑上的 AI 助手。<b>设置 → MCP</b> 会显示地址和带有你的令牌的命令；Claude Code 用法：',
        "app_mcp_catalog": '要在本站查找插件，AI 代理可以使用<a href="{ai}">目录自己的 MCP 服务器</a>。',
        "app_sha": "安装程序 SHA-256：",
        "flavors": FLAVORS,
        "kind": {"addon": "插件", "library": "库"},
        "date": "{y}年{m}{d}日",
        "months": ["1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"],
    },
    "zh-tw": {
        "lang_name": "繁體中文",
        "lang_label": "語言",
        "title": "Forever Addons",
        "hero": "來自所有作者的 WoW Forever 插件",
        "tagline": "魔獸世界：Forever 的插件與函式庫匯集在一個目錄裡，向所有作者開放。可以在這裡下載，也可以用 Forever "
                   "Addons 程式一鍵安裝並保持更新。",
        "addons": "插件",
        "libraries": "函式庫",
        "libraries_intro": "內含 WoW Forever 自身資料的 LibStub 函式庫，任何插件都能使用。函式庫中的資料每天重新產生三次。",
        "download": "下載",
        "install_in_fa": "在 Forever Addons 中安裝",
        "details": "詳細資訊",
        "version": "版本",
        "released": "發布日期",
        "licence": "授權",
        "author": "作者",
        "game": "遊戲",
        "no_release": "尚無發布版本",
        "filter": "搜尋插件",
        "nothing": "沒有符合的結果。",
        "fa_text": "Forever Addons 是一款免費的 Windows 程式，可從本目錄、CurseForge、Wago、WoWInterface 與 GitHub "
                   "安裝插件，並保持更新。",
        "fa_btn": "取得 Forever Addons",
        "ai_title": "給 AI 代理",
        "ai_teaser": "AI 代理與助理可以自由使用這裡的一切。請把它們連接到目錄的 MCP 伺服器，或讓它們閱讀 llms.txt。",
        "ai_more": "如何連接",
        "install": "安裝",
        "install_fa": '使用 <a href="{fa}">Forever Addons</a>：透過 GitHub 位址 <code>{github}</code> 安裝。'
                      '如果已安裝該程式，上方的安裝按鈕會直接開啟它。',
        "install_zip": "手動安裝：把 zip 解壓縮到 <code>World of Warcraft\\_forever_\\Interface\\AddOns</code>"
                       "（正式服為 <code>_retail_</code>），然後重新啟動遊戲。",
        "install_src": "目前還沒有發布 zip：請從 GitHub 取得程式碼。",
        "embed": "在你的插件中使用",
        "embed_intro": "在 LibStub 之後引入它，或讓 BigWigs 打包器取得它的最新發布版本：",
        "agents_note": "它的 AGENTS.md 會告訴 AI 代理使用它所需的一切。",
        "dataset": "同樣的資料也提供 JSON 格式，供插件以外的程式使用：",
        "whats_new": "{version} 更新內容",
        "readme": "README",
        "fork_of": "{x} 的分支，包含修正。",
        "all": "所有插件",
        "updated": "目錄更新於 {date}",
        "footer": '作者 <a href="{github}">Danpiel</a>。目錄向所有作者開放：使用 Battle.net 登入即可新增你的插件。'
                  '<a href="{source}">網站原始碼</a>採用 MIT 授權。',
        "nav_app": "程式",
        "nav_upload": "新增插件",
        "nav_account": "帳戶",
        "website": "網站",
        "install_fa_wowf": '使用 <a href="{fa}">Forever Addons</a>：上方的安裝按鈕會直接在程式中開啟這個插件。'
                           '也可以在程式中依名稱 <code>{name}</code> 搜尋它。',
        "embed_intro_zip": "把它放進你插件的 Libs 資料夾，並在 LibStub 之後載入：",
        "decimal": ".",
        "app_title": "Windows 插件管理器",
        "app_pitch": "在一個視窗裡從各大網站搜尋、安裝及更新魔獸世界插件。為 WoW Forever 打造。",
        "app_download": "下載 Windows 版",
        "app_size": "{mb} MB",
        "app_note": "Windows 10 與 11 · 免費 · 無需系統管理員權限",
        "app_shot_alt": "Forever Addons 視窗正在「全部更新」：Books on map 剛更新完成並以綠色標示，CozyFire 正在下載"
                        "（63%），DungeonJournal 正在解壓縮，兩者都有進度列；EllesmereUI 在佇列中等候，按鈕上顯示「已更新 1／4」",
        "app_f1_h": "一次搜尋，所有網站",
        "app_f1": "同時搜尋 CurseForge、Wago、WoWInterface、GitHub 與本目錄。多個網站上的同一個插件只顯示一次，"
                  "下載的是適合你遊戲用戶端的檔案。",
        "app_f2_h": "更新前先備份",
        "app_f2": "自動辨識已安裝的插件，一個按鈕全部更新。舊資料夾會先備份，插件設定（WTF、SavedVariables）不會被更動。",
        "app_f3_h": "透過連結或 zip 安裝",
        "app_f3": "把插件頁面的網址貼到搜尋框，在網站上點選「在 Forever Addons 中安裝」，或把 zip 拖進視窗："
                  "壓縮檔會先經防毒軟體檢查，確認後才會安裝。",
        "app_f4_h": "供 AI 助理使用的 MCP",
        "app_f4": "程式執行時，Claude Code 等 AI 助理可以透過它的 MCP 伺服器搜尋、安裝及更新插件，同樣會先備份。",
        "app_end": "免費，不需帳號。程式會提示自己的新版本，點一下即可更新。",
        "app_changes_ru": "更新日誌以俄語撰寫。",
        "app_mcp": 'Forever Addons 執行時（視窗開啟或在系統匣中），會在 <code>http://127.0.0.1:47616/mcp</code> '
                   '回應這台電腦上的 AI 助理。<b>設定 → MCP</b> 會顯示網址和含有你的權杖的指令；Claude Code 用法：',
        "app_mcp_catalog": '要在本站尋找插件，AI 代理可以使用<a href="{ai}">目錄本身的 MCP 伺服器</a>。',
        "app_sha": "安裝程式 SHA-256：",
        "flavors": FLAVORS,
        "kind": {"addon": "插件", "library": "函式庫"},
        "date": "{y}年{m}{d}日",
        "months": ["1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"],
    },
}

_PATHS = ("/llms.txt", "/llms-full.txt", "/catalog.json", "/addons/&lt;name&gt;.md", "/addons/&lt;name&gt;.json")


def _ai(title, lead, mcp_h, mcp, tools, connect_h, claude_code, json_cfg, web, text_h, text, libs_h, libs):
    return {"title": title, "lead": lead, "mcp_h": mcp_h, "mcp": mcp, "tools": tools, "connect_h": connect_h,
            "claude_code": claude_code, "json_cfg": json_cfg, "web": web, "text_h": text_h,
            "text": list(zip(_PATHS, text)), "libs_h": libs_h, "libs": libs}


AI = {
    "en": _ai(
        "For AI agents",
        "AI agents, assistants and the tools they drive may use everything in this catalog freely, "
        "without asking: read it, quote it, recommend these addons to people, and embed the libraries "
        "in the addons they write. The libraries and their data are MIT; copies of the data keep the "
        "credit line in each library's NOTICE.md.",
        "MCP server",
        "Remote MCP over Streamable HTTP; reading the catalog needs no sign-in:",
        "Tools: <code>list_addons</code> (filter by kind or game), <code>get_addon</code> (everything about "
        "one: versions, download, install, release notes, README, AGENTS.md) and <code>search_catalog</code>. "
        "Authors publish with an API key from their account page (<code>Authorization: Bearer</code>): "
        "<code>upload_addon</code>, <code>upload_addon_from_url</code>, <code>my_addons</code>, "
        "<code>update_addon_info</code> and <code>whoami</code>; an addon's first version waits for review. "
        "Resources: the catalog and each addon's page as markdown.",
        "Connect",
        "Claude Code:",
        "Clients configured with JSON (Claude Desktop, Cursor, VS Code and others):",
        "Claude.ai, ChatGPT and other web clients: add a custom connector with the URL above.",
        "Plain text and JSON",
        ["the catalog in brief, with links", "every addon's page with its whole README", "every addon as JSON",
         "one addon as markdown", "one addon as JSON, README included"],
        "The libraries' AGENTS.md",
        "Each library has an AGENTS.md for agents: what's in it, how to embed it, its API at a glance and "
        "the facts to get right."),
    "ru": _ai(
        "Для ИИ-агентов",
        "ИИ-агенты, ассистенты и программы, которыми они управляют, могут свободно и без спроса "
        "пользоваться всем, что есть в каталоге: читать, цитировать, советовать эти аддоны людям и "
        "встраивать библиотеки в аддоны, которые пишут. Библиотеки и их данные под лицензией MIT; "
        "в копиях данных сохраняется строка об источниках из NOTICE.md библиотеки.",
        "MCP-сервер",
        "Удалённый MCP по Streamable HTTP; читать каталог можно без входа:",
        "Инструменты: <code>list_addons</code> (с фильтром по типу или игре), <code>get_addon</code> (всё об "
        "одном аддоне: версии, загрузка, установка, изменения, README, AGENTS.md) и <code>search_catalog</code>. "
        "Авторы публикуют аддоны с API-ключом со страницы своего аккаунта (<code>Authorization: Bearer</code>): "
        "<code>upload_addon</code>, <code>upload_addon_from_url</code>, <code>my_addons</code>, "
        "<code>update_addon_info</code> и <code>whoami</code>; первая версия аддона ждёт проверки. "
        "Ресурсы: каталог и страница каждого аддона в markdown.",
        "Подключение",
        "Claude Code:",
        "Клиенты с настройкой в JSON (Claude Desktop, Cursor, VS Code и другие):",
        "Claude.ai, ChatGPT и другие веб-клиенты: добавьте свой коннектор с адресом выше.",
        "Текст и JSON",
        ["каталог кратко, со ссылками", "страницы всех аддонов с полными README", "все аддоны в JSON",
         "один аддон в markdown", "один аддон в JSON, с README"],
        "AGENTS.md библиотек",
        "У каждой библиотеки есть AGENTS.md для агентов: что в ней, как её встроить, её функции и факты, "
        "в которых легко ошибиться."),
    "de": _ai(
        "Für KI-Agenten",
        "KI-Agenten, Assistenten und die Werkzeuge, die sie steuern, dürfen alles in diesem Katalog frei und "
        "ohne Nachfrage nutzen: lesen, zitieren, diese Addons Menschen empfehlen und die Bibliotheken in die "
        "Addons einbauen, die sie schreiben. Die Bibliotheken und ihre Daten stehen unter der MIT-Lizenz; "
        "Kopien der Daten behalten die Quellenzeile aus der NOTICE.md der jeweiligen Bibliothek.",
        "MCP-Server",
        "Remote-MCP über Streamable HTTP; zum Lesen des Katalogs ist keine Anmeldung nötig:",
        "Werkzeuge: <code>list_addons</code> (nach Art oder Spiel filtern), <code>get_addon</code> (alles zu "
        "einem Addon: Versionen, Download, Installation, Änderungen, README, AGENTS.md) und "
        "<code>search_catalog</code>. Autoren veröffentlichen mit einem API-Schlüssel von ihrer Kontoseite "
        "(<code>Authorization: Bearer</code>): <code>upload_addon</code>, <code>upload_addon_from_url</code>, "
        "<code>my_addons</code>, <code>update_addon_info</code> und <code>whoami</code>; die erste Version eines "
        "Addons wartet auf eine Prüfung. Ressourcen: der Katalog und die Seite jedes Addons als Markdown.",
        "Verbinden",
        "Claude Code:",
        "Clients, die per JSON konfiguriert werden (Claude Desktop, Cursor, VS Code und andere):",
        "Claude.ai, ChatGPT und andere Web-Clients: Füge einen eigenen Connector mit der obigen URL hinzu.",
        "Klartext und JSON",
        ["der Katalog in Kürze, mit Links", "die Seite jedes Addons mit dem ganzen README",
         "jedes Addon als JSON", "ein Addon als Markdown", "ein Addon als JSON, inklusive README"],
        "Die AGENTS.md der Bibliotheken",
        "Jede Bibliothek hat eine AGENTS.md für Agenten: was drinsteckt, wie man sie einbindet, ihre API auf "
        "einen Blick und die Fakten, die man richtig haben muss."),
    "fr": _ai(
        "Pour les agents IA",
        "Les agents IA, les assistants et les outils qu'ils pilotent peuvent utiliser librement tout ce que "
        "contient ce catalogue, sans demander : le lire, le citer, recommander ces addons aux gens et intégrer "
        "les bibliothèques dans les addons qu'ils écrivent. Les bibliothèques et leurs données sont sous licence "
        "MIT ; les copies des données gardent la ligne de crédits du NOTICE.md de chaque bibliothèque.",
        "Serveur MCP",
        "MCP distant via Streamable HTTP ; lire le catalogue ne demande aucune connexion :",
        "Outils : <code>list_addons</code> (filtre par type ou par jeu), <code>get_addon</code> (tout sur un "
        "addon : versions, téléchargement, installation, notes de version, README, AGENTS.md) et "
        "<code>search_catalog</code>. Les auteurs publient avec une clé d'API prise sur la page de leur compte "
        "(<code>Authorization: Bearer</code>) : <code>upload_addon</code>, <code>upload_addon_from_url</code>, "
        "<code>my_addons</code>, <code>update_addon_info</code> et <code>whoami</code> ; la première version d'un "
        "addon attend une vérification. Ressources : le catalogue et la page de chaque addon en markdown.",
        "Connexion",
        "Claude Code :",
        "Clients configurés en JSON (Claude Desktop, Cursor, VS Code et d'autres) :",
        "Claude.ai, ChatGPT et les autres clients web : ajoutez un connecteur personnalisé avec l'URL ci-dessus.",
        "Texte brut et JSON",
        ["le catalogue en bref, avec des liens", "la page de chaque addon avec son README complet",
         "chaque addon en JSON", "un addon en markdown", "un addon en JSON, README compris"],
        "Les AGENTS.md des bibliothèques",
        "Chaque bibliothèque a un AGENTS.md pour les agents : ce qu'elle contient, comment l'intégrer, son API "
        "en un coup d'œil et les points à ne pas rater."),
    "es": _ai(
        "Para agentes de IA",
        "Los agentes de IA, los asistentes y las herramientas que manejan pueden usar libremente todo lo de "
        "este catálogo, sin pedir permiso: leerlo, citarlo, recomendar estos addons a la gente e integrar las "
        "bibliotecas en los addons que escriben. Las bibliotecas y sus datos son MIT; las copias de los datos "
        "conservan la línea de créditos del NOTICE.md de cada biblioteca.",
        "Servidor MCP",
        "MCP remoto sobre Streamable HTTP; para leer el catálogo no hace falta iniciar sesión:",
        "Herramientas: <code>list_addons</code> (filtra por tipo o juego), <code>get_addon</code> (todo sobre "
        "un addon: versiones, descarga, instalación, novedades, README, AGENTS.md) y "
        "<code>search_catalog</code>. Los autores publican con una clave de API de la página de su cuenta "
        "(<code>Authorization: Bearer</code>): <code>upload_addon</code>, <code>upload_addon_from_url</code>, "
        "<code>my_addons</code>, <code>update_addon_info</code> y <code>whoami</code>; la primera versión de un "
        "addon espera una revisión. Recursos: el catálogo y la página de cada addon en markdown.",
        "Conectar",
        "Claude Code:",
        "Clientes que se configuran con JSON (Claude Desktop, Cursor, VS Code y otros):",
        "Claude.ai, ChatGPT y otros clientes web: añade un conector personalizado con la URL de arriba.",
        "Texto plano y JSON",
        ["el catálogo en breve, con enlaces", "la página de cada addon con todo su README",
         "cada addon en JSON", "un addon en markdown", "un addon en JSON, con el README"],
        "El AGENTS.md de las bibliotecas",
        "Cada biblioteca tiene un AGENTS.md para agentes: qué contiene, cómo integrarla, su API de un vistazo y "
        "los datos que hay que tener claros."),
    "it": _ai(
        "Per gli agenti IA",
        "Gli agenti IA, gli assistenti e gli strumenti che pilotano possono usare liberamente tutto ciò che "
        "c'è in questo catalogo, senza chiedere: leggerlo, citarlo, consigliare questi addon alle persone e "
        "integrare le librerie negli addon che scrivono. Le librerie e i loro dati sono MIT; le copie dei dati "
        "mantengono la riga dei crediti del NOTICE.md di ogni libreria.",
        "Server MCP",
        "MCP remoto via Streamable HTTP; per leggere il catalogo non serve accedere:",
        "Strumenti: <code>list_addons</code> (filtra per tipo o gioco), <code>get_addon</code> (tutto su un "
        "addon: versioni, download, installazione, novità, README, AGENTS.md) e "
        "<code>search_catalog</code>. Gli autori pubblicano con una chiave API presa dalla pagina del loro account "
        "(<code>Authorization: Bearer</code>): <code>upload_addon</code>, <code>upload_addon_from_url</code>, "
        "<code>my_addons</code>, <code>update_addon_info</code> e <code>whoami</code>; la prima versione di un "
        "addon attende una revisione. Risorse: il catalogo e la pagina di ogni addon in markdown.",
        "Collegamento",
        "Claude Code:",
        "Client configurati con JSON (Claude Desktop, Cursor, VS Code e altri):",
        "Claude.ai, ChatGPT e altri client web: aggiungi un connettore personalizzato con l'URL qui sopra.",
        "Testo semplice e JSON",
        ["il catalogo in breve, con i link", "la pagina di ogni addon con tutto il suo README",
         "ogni addon in JSON", "un addon in markdown", "un addon in JSON, README incluso"],
        "L'AGENTS.md delle librerie",
        "Ogni libreria ha un AGENTS.md per gli agenti: cosa contiene, come integrarla, la sua API in breve e "
        "i fatti da non sbagliare."),
    "pt-br": _ai(
        "Para agentes de IA",
        "Agentes de IA, assistentes e as ferramentas que eles controlam podem usar livremente tudo neste "
        "catálogo, sem pedir permissão: ler, citar, recomendar esses addons às pessoas e incluir as "
        "bibliotecas nos addons que escrevem. As bibliotecas e os dados delas são MIT; as cópias dos dados "
        "mantêm a linha de créditos do NOTICE.md de cada biblioteca.",
        "Servidor MCP",
        "MCP remoto por Streamable HTTP; para ler o catálogo não é preciso fazer login:",
        "Ferramentas: <code>list_addons</code> (filtra por tipo ou jogo), <code>get_addon</code> (tudo sobre "
        "um addon: versões, download, instalação, novidades, README, AGENTS.md) e "
        "<code>search_catalog</code>. Os autores publicam com uma chave de API da página da conta deles "
        "(<code>Authorization: Bearer</code>): <code>upload_addon</code>, <code>upload_addon_from_url</code>, "
        "<code>my_addons</code>, <code>update_addon_info</code> e <code>whoami</code>; a primeira versão de um "
        "addon aguarda revisão. Recursos: o catálogo e a página de cada addon em markdown.",
        "Conectar",
        "Claude Code:",
        "Clientes configurados com JSON (Claude Desktop, Cursor, VS Code e outros):",
        "Claude.ai, ChatGPT e outros clientes web: adicione um conector personalizado com a URL acima.",
        "Texto simples e JSON",
        ["o catálogo em resumo, com links", "a página de cada addon com o README completo",
         "cada addon em JSON", "um addon em markdown", "um addon em JSON, com o README"],
        "O AGENTS.md das bibliotecas",
        "Cada biblioteca tem um AGENTS.md para agentes: o que há nela, como incluí-la, a API dela em resumo e "
        "os fatos que precisam estar certos."),
    "ko": _ai(
        "AI 에이전트용",
        "AI 에이전트, 어시스턴트, 그리고 그들이 다루는 도구는 이 카탈로그의 모든 내용을 허락 없이 자유롭게 사용할 "
        "수 있습니다. 읽고, 인용하고, 이 애드온을 사람들에게 추천하고, 직접 만드는 애드온에 라이브러리를 넣어도 "
        "됩니다. 라이브러리와 그 데이터는 MIT 라이선스이며, 데이터를 복사할 때는 각 라이브러리의 NOTICE.md에 있는 "
        "출처 문구를 유지해야 합니다.",
        "MCP 서버",
        "Streamable HTTP 기반 원격 MCP입니다. 카탈로그를 읽는 데는 로그인이 필요 없습니다.",
        "도구: <code>list_addons</code>(종류나 게임으로 필터링), <code>get_addon</code>(애드온 하나의 모든 정보: "
        "버전, 다운로드, 설치, 변경 사항, README, AGENTS.md), <code>search_catalog</code>. "
        "제작자는 계정 페이지에서 받은 API 키(<code>Authorization: Bearer</code>)로 게시합니다: "
        "<code>upload_addon</code>, <code>upload_addon_from_url</code>, <code>my_addons</code>, "
        "<code>update_addon_info</code>, <code>whoami</code>. 애드온의 첫 버전은 검토를 기다립니다. "
        "리소스: 카탈로그와 각 애드온 페이지(마크다운).",
        "연결",
        "Claude Code:",
        "JSON으로 설정하는 클라이언트(Claude Desktop, Cursor, VS Code 등):",
        "Claude.ai, ChatGPT 등 웹 클라이언트: 위 주소로 사용자 지정 커넥터를 추가하세요.",
        "일반 텍스트와 JSON",
        ["링크가 포함된 카탈로그 요약", "모든 애드온 페이지와 전체 README", "모든 애드온을 JSON으로",
         "애드온 하나를 마크다운으로", "README를 포함한 애드온 하나를 JSON으로"],
        "라이브러리의 AGENTS.md",
        "각 라이브러리에는 에이전트용 AGENTS.md가 있습니다. 구성 내용, 포함하는 방법, API 개요, 그리고 꼭 알아야 "
        "할 사항이 들어 있습니다."),
    "zh-cn": _ai(
        "面向 AI 代理",
        "AI 代理、助手以及它们操控的工具，可以不经询问、自由使用本目录中的一切：阅读、引用、向人们推荐这些插件，"
        "也可以把这些库嵌入它们编写的插件。这些库及其数据采用 MIT 许可证；复制数据时需保留各个库 NOTICE.md 中的来源说明。",
        "MCP 服务器",
        "基于 Streamable HTTP 的远程 MCP，读取目录无需登录：",
        "工具：<code>list_addons</code>（按类型或游戏筛选）、<code>get_addon</code>（某个插件的全部信息：版本、下载、"
        "安装、更新说明、README、AGENTS.md）和 <code>search_catalog</code>。作者使用账户页面上的 API 密钥"
        "（<code>Authorization: Bearer</code>）发布：<code>upload_addon</code>、<code>upload_addon_from_url</code>、"
        "<code>my_addons</code>、<code>update_addon_info</code> 和 <code>whoami</code>；插件的第一个版本需等待审核。"
        "资源：目录以及每个插件的 Markdown 页面。",
        "连接",
        "Claude Code：",
        "使用 JSON 配置的客户端（Claude Desktop、Cursor、VS Code 等）：",
        "Claude.ai、ChatGPT 等网页客户端：使用上面的地址添加自定义连接器。",
        "纯文本与 JSON",
        ["目录简介，附链接", "每个插件的页面，含完整 README", "所有插件的 JSON", "单个插件的 Markdown",
         "单个插件的 JSON，含 README"],
        "各库的 AGENTS.md",
        "每个库都有一份给代理看的 AGENTS.md：库里有什么、如何嵌入、API 概览，以及必须弄对的要点。"),
    "zh-tw": _ai(
        "給 AI 代理",
        "AI 代理、助理以及它們操作的工具，可以不經詢問、自由使用本目錄中的一切：閱讀、引用、向大家推薦這些插件，"
        "也可以把這些函式庫嵌入它們撰寫的插件。這些函式庫及其資料採用 MIT 授權；複製資料時需保留各函式庫 NOTICE.md 中的來源說明。",
        "MCP 伺服器",
        "透過 Streamable HTTP 的遠端 MCP，讀取目錄不需登入：",
        "工具：<code>list_addons</code>（依類型或遊戲篩選）、<code>get_addon</code>（某個插件的所有資訊：版本、下載、"
        "安裝、更新說明、README、AGENTS.md）與 <code>search_catalog</code>。作者使用帳戶頁面上的 API 金鑰"
        "（<code>Authorization: Bearer</code>）發布：<code>upload_addon</code>、<code>upload_addon_from_url</code>、"
        "<code>my_addons</code>、<code>update_addon_info</code> 與 <code>whoami</code>；插件的第一個版本需等待審核。"
        "資源：目錄以及每個插件的 Markdown 頁面。",
        "連接",
        "Claude Code：",
        "使用 JSON 設定的用戶端（Claude Desktop、Cursor、VS Code 等）：",
        "Claude.ai、ChatGPT 等網頁用戶端：使用上面的網址新增自訂連接器。",
        "純文字與 JSON",
        ["目錄簡介，附連結", "每個插件的頁面，含完整 README", "所有插件的 JSON", "單一插件的 Markdown",
         "單一插件的 JSON，含 README"],
        "各函式庫的 AGENTS.md",
        "每個函式庫都有一份給代理看的 AGENTS.md：裡面有什麼、如何嵌入、API 概覽，以及必須弄對的重點。"),
}
