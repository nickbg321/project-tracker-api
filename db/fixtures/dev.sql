-- Sample data for local development. Run it with "make seed".
--
-- Every project is one of the types in seed_types below. Its name, description
-- and tasks all come from that type, so they always belong together. To add
-- variety, add lines to a type or add a new type.
--
-- Every value is derived from the project and task numbers, so running this
-- again adds nothing, and a higher PROJECTS only adds the missing projects.
-- Data you created yourself is left alone. After changing the texts, empty the
-- database first: projects that are already there keep their old ones.

\set ON_ERROR_STOP on
\if :{?projects} \else \set projects 20000 \endif

BEGIN;

-- A repeatable "random" number from 0 up to 1 for each key.
CREATE FUNCTION pg_temp.rnd(key text) RETURNS float8 LANGUAGE sql IMMUTABLE AS
$$ SELECT (hashtextextended(key, 0) & 2147483647) / 2147483648.0 $$;

CREATE FUNCTION pg_temp.pick(options text[], key text) RETURNS text LANGUAGE sql IMMUTABLE AS
$$ SELECT options[1 + floor(pg_temp.rnd(key) * cardinality(options))::int] $$;

-- Turns a block of text into a list with one entry per line.
CREATE FUNCTION pg_temp.lines(block text) RETURNS text[] LANGUAGE sql IMMUTABLE AS
$$ SELECT regexp_split_to_array(btrim(block, E' \n'), '\s*\n\s*') $$;

-- titles, descriptions: a project gets one title, and most get a description.
-- trades:     the kinds of business that would run this project.
-- milestones: tasks that happen once, in the order they are done.
-- parts, steps: every step (in order) can be done for every part.
CREATE TEMP TABLE seed_types (
    type int GENERATED ALWAYS AS IDENTITY (START WITH 0 MINVALUE 0),
    titles text[], trades text[], descriptions text[], milestones text[], parts text[], steps text[]
) ON COMMIT DROP;

INSERT INTO seed_types (titles, trades, descriptions, milestones, parts, steps) VALUES
(
    '{Website redesign,New website,Website relaunch}',
    '{Bakery,Dental,Law,Hotel,Gardens,Architects,Yoga,Vets}',
    pg_temp.lines('
        Make the site work well on phones.
        Faster site that staff can update.
        Make prices and opening hours easy to find.
        Replace the outdated site.
        Fresh look, same content.'),
    pg_temp.lines('
        Hold the kick-off meeting with the client
        Review visitor statistics for the current website
        Agree on the list of pages
        Choose the colours and fonts
        Set up the staging site
        Set up the content editor accounts
        Connect the contact form to the client''s inbox
        Redirect the old page addresses to the new ones
        Test the site in all major browsers
        Train the client''s staff to edit pages
        Switch the domain to the new website
        Check for broken links after launch'),
    pg_temp.lines('
        home page
        about page
        contact page
        services page
        team page
        careers page
        blog overview
        blog article page
        FAQ page
        price list
        booking page
        photo gallery
        testimonials page
        search results page
        "page not found" page
        privacy policy page
        newsletter sign-up form
        main menu
        footer
        locations page
        news page
        press page'),
    pg_temp.lines('
        Collect requirements for the %s
        Sketch the layout of the %s
        Write the text for the %s
        Design the %s
        Get client feedback on the %s
        Update the %s design
        Build the %s
        Test the %s on phones and tablets
        Check the %s for accessibility
        Fix issues on the %s')
),
(
    '{Mobile app,Customer app,Booking app}',
    '{Gym,Coffee,Pharmacy,Cinema,Bikes,Pizza,Car Wash,Salon}',
    pg_temp.lines('
        Book and pay by phone.
        First app for iOS and Android.
        Replace phone bookings.
        Bookings, payments and loyalty points.
        Main features only for now.'),
    pg_temp.lines('
        Interview regular customers
        Agree on the features for the first version
        Create the clickable prototype
        Test the prototype with five customers
        Set up the build pipeline
        Register the app store accounts
        Connect the payment provider
        Add crash reporting
        Invite the first beta testers
        Write the app store texts
        Submit the app for store review
        Release version 1.0'),
    pg_temp.lines('
        sign-up screen
        login screen
        password reset screen
        home screen
        search screen
        booking screen
        booking confirmation screen
        order history screen
        payment screen
        saved cards screen
        loyalty points screen
        voucher screen
        profile screen
        notification settings
        opening hours screen
        store finder map
        customer support chat
        feedback form
        receipt screen
        language settings
        welcome tour
        favourites screen'),
    pg_temp.lines('
        Write the user stories for the %s
        Sketch the %s
        Design the %s
        Review the %s design with the client
        Build the %s for iOS
        Build the %s for Android
        Connect the %s to the server
        Write automated tests for the %s
        Test the %s offline
        Fix bugs reported in the %s')
),
(
    '{Office move,Office relocation,New office}',
    '{Insurance,Accounting,Law,Travel,Recruiting,Publishing,Engineering,Translations}',
    pg_temp.lines('
        Move to a larger office.
        Move before the lease ends.
        Bring both teams together.
        Move over a single weekend.
        Closer to the city centre.'),
    pg_temp.lines('
        Sign the lease for the new office
        Give notice on the old office
        Draw the floor plan with desk positions
        Compare quotes from three moving companies
        Book the moving company
        Order the internet connection
        Announce the new address
        Order keys and access cards for all staff
        Pack personal desks into labelled boxes
        Set up desks and computers in the new office
        Clean the old office
        Hand back the keys to the old office'),
    pg_temp.lines('
        reception furniture
        meeting room tables
        office chairs
        standing desks
        filing cabinets
        printers
        network equipment
        desk phones
        monitors
        video conference equipment
        whiteboards
        kitchen appliances
        coffee machine
        archive boxes
        safe
        bookshelves
        office plants
        framed pictures
        first aid supplies
        stationery stock
        lockers
        projector'),
    pg_temp.lines('
        List and count: %s
        Keep or replace: %s
        Measure for the new floor plan: %s
        Sell or donate extras: %s
        Add to the insurance list: %s
        Pack and label: %s
        Load onto the truck: %s
        Unpack in the new office: %s
        Check for transport damage: %s
        Update the inventory: %s')
),
(
    '{Kitchen renovation,New kitchen,Kitchen refit}',
    '{Restaurant,Bistro,Hotel,Catering,Steakhouse,Brasserie,Tavern,Grill}',
    pg_temp.lines('
        Replace the old equipment.
        Make room for more orders.
        Meet the new hygiene rules.
        Closed for three weeks at most.
        Better layout for the chefs.'),
    pg_temp.lines('
        Measure the existing kitchen
        Agree on the new layout with the head chef
        Apply for the building permit
        Hire the plumber and the electrician
        Tell guests about the closing dates
        Remove the old equipment
        Renew the water and gas pipes
        Install the new wiring
        Tile the floor and walls
        Pass the fire safety inspection
        Pass the health inspection
        Cook a test menu with the full team'),
    pg_temp.lines('
        gas range
        convection oven
        pizza oven
        deep fryer
        charcoal grill
        extraction hood
        walk-in fridge
        freezer
        dishwasher
        prep tables
        hand wash sink
        double sink
        shelving
        heat lamps
        ice machine
        food processor
        stand mixer
        vacuum sealer
        fire suppression system
        grease trap
        waste bins
        ticket printer'),
    pg_temp.lines('
        Agree with the chef: %s
        Compare models: %s
        Request quotes: %s
        Order: %s
        Confirm the delivery date: %s
        Check the delivery for damage: %s
        Install: %s
        Check that it works: %s
        Add to the cleaning schedule: %s
        File the manual and warranty: %s')
),
(
    '{Customer conference,Annual conference,Customer day}',
    '{Software,Medical,Solar,Tools,Logistics,Insurance,Robotics,Packaging}',
    pg_temp.lines('
        Talks and product demos.
        Two days with 300 guests.
        Present the new products.
        Talks, workshops and a dinner.
        Ticket sales cover half the costs.'),
    pg_temp.lines('
        Agree on the date and the budget
        Visit three possible venues
        Sign the venue contract
        Invite the keynote speaker
        Open the call for talks
        Publish the event website
        Open registration
        Publish the final schedule
        Send joining instructions to all attendees
        Rehearse the opening session
        Run the event
        Send the feedback survey to attendees'),
    pg_temp.lines('
        lunch catering
        coffee breaks
        evening dinner
        stage and lighting
        sound system
        live stream
        video recording
        photographer
        name badges
        printed programme
        signs and banners
        attendee gift bags
        hotel rooms for speakers
        airport shuttle
        registration desk staff
        security staff
        cloakroom
        wireless internet
        workshop room furniture
        sign language interpreters
        first aid team
        exhibition stands'),
    pg_temp.lines('
        Define what we need: %s
        Find suppliers: %s
        Compare quotes: %s
        Get budget approval: %s
        Sign the contract: %s
        Pay the deposit: %s
        Confirm final numbers: %s
        Brief the supplier: %s
        Check on site the day before: %s
        Pay the final invoice: %s')
),
(
    '{Hiring round,Recruitment drive,Team expansion}',
    '{Software,Logistics,Robotics,Solar,Pharmacy,Games,Medical,Travel}',
    pg_temp.lines('
        Fill all open roles this year.
        Staff for the new office.
        Fill the longest open roles first.
        Grow the team.
        Referrals come first.'),
    pg_temp.lines('
        Agree on the hiring plan and budget
        Update the careers page
        Choose the job boards
        Set up the applicant tracking system
        Train managers to run structured interviews
        Announce the referral bonus to staff
        Attend the local job fair
        Review the number of applications per channel
        Prepare the employment contract template
        Order laptops for the new hires
        Plan the first week for the new hires
        Report the results to management'),
    pg_temp.lines('
        backend developer
        frontend developer
        mobile developer
        data analyst
        product manager
        product designer
        QA engineer
        support agent
        support team lead
        sales manager
        account manager
        marketing manager
        content writer
        office manager
        accountant
        payroll specialist
        recruiter
        legal counsel
        security engineer
        system administrator
        operations manager
        technical writer'),
    pg_temp.lines('
        Define the %s role
        Set the %s salary range
        Write the %s job ad
        Publish the %s job ad
        Screen %s applications
        Hold %s phone interviews
        Hold %s on-site interviews
        Choose the %s
        Check %s references
        Send the %s offer')
),
(
    '{CRM migration,New CRM,Customer data move}',
    '{Insurance,Homes,Telecom,Cars,Energy,Wholesale,Medical,Travel}',
    pg_temp.lines('
        Move from spreadsheets to a CRM.
        Replace the old CRM.
        One shared view of every customer.
        No data may be lost.
        Switch outside business hours.'),
    pg_temp.lines('
        List all systems that hold customer data
        Choose the new CRM
        Sign the data processing agreement
        Set up user accounts and roles
        Back up the old system
        Run a full trial migration
        Train the sales team
        Train the support team
        Get sign-off from the head of sales
        Switch everyone to the new CRM
        Make the old system read-only
        Collect feedback after the first month'),
    pg_temp.lines('
        customer accounts
        contact persons
        postal addresses
        open deals
        closed deals
        price agreements
        contracts
        invoices
        support tickets
        call notes
        email history
        meeting notes
        marketing consents
        newsletter subscribers
        supplier records
        partner records
        product catalogue
        sales territories
        sales targets
        warranty records
        complaint records
        attached documents'),
    pg_temp.lines('
        Find the owner of the data: %s
        Map the fields to the new CRM: %s
        Remove duplicates: %s
        Correct incomplete records: %s
        Write the import script: %s
        Run a test import: %s
        Compare record counts: %s
        Fix import errors: %s
        Run the final import: %s
        Get the imported data approved: %s')
),
(
    '{Security audit,Security review,Security fixes}',
    '{Bank,Hospital,Insurance,Accounting,College,Pharmacy,Energy,Law}',
    pg_temp.lines('
        Find and fix weak spots.
        Prepare for certification.
        Review who can access what.
        Close the gaps found last year.
        Report goes to the board.'),
    pg_temp.lines('
        Agree on the scope of the audit
        Collect the existing security policies
        Interview the system administrators
        Run the external penetration test
        Rank the findings by risk
        Present the first findings to management
        Send a test phishing email to staff
        Run security training for all staff
        Practise the response to a security incident
        Repeat the penetration test
        Write the final report
        Present the results to the board'),
    pg_temp.lines('
        email system
        file server
        customer portal
        payroll system
        accounting software
        HR system
        VPN
        office Wi-Fi
        guest Wi-Fi
        firewall
        backup system
        company laptops
        company phones
        public website
        customer database
        door access system
        video cameras
        phone system
        printers
        cloud storage
        intranet
        test environment'),
    pg_temp.lines('
        Document the current setup: %s
        List everyone with access: %s
        Remove unused accounts: %s
        Scan for known vulnerabilities: %s
        Install missing security updates: %s
        Replace shared passwords: %s
        Turn on two-factor login: %s
        Turn on access logging: %s
        Retest after the fixes: %s
        Record the remaining risks: %s')
),
(
    '{Staff training,Training courses,Training academy}',
    '{Markets,Hotel,Care,Logistics,Furniture,Airport,Call Centre,Electronics}',
    pg_temp.lines('
        Get new staff ready in two weeks.
        Short courses, under an hour each.
        Same basic training for everyone.
        Replace the one-off workshops.
        Courses staff can take any time.'),
    pg_temp.lines('
        Ask team leads which skills are missing
        Agree on the list of courses
        Choose the learning platform
        Set up the learning platform
        Recruit trainers from the existing staff
        Create the course template
        Run a pilot with one team
        Create accounts for all employees
        Announce the programme to all staff
        Add training goals to the yearly reviews
        Count finished courses
        Plan the courses for next year'),
    pg_temp.lines('
        customer service
        handling complaints
        workplace safety
        fire safety
        first aid
        data protection
        phone etiquette
        cash handling
        shift planning
        teamwork
        time management
        leading a team
        giving feedback
        conflict resolution
        onboarding new colleagues
        product knowledge
        using the till
        stock handling
        safe lifting
        cleaning standards
        theft prevention
        serving customers in English'),
    pg_temp.lines('
        Set the learning goals for the "%s" course
        Write the outline of the "%s" course
        Create the slides for the "%s" course
        Record the video for the "%s" course
        Write the quiz for the "%s" course
        Have an expert review the "%s" course
        Try out the "%s" course
        Improve the "%s" course
        Publish the "%s" course
        Review the quiz results of the "%s" course')
),
(
    '{Product launch,Launch campaign,Marketing campaign}',
    '{Cosmetics,Outdoor,Coffee,Brewery,Bicycles,Kitchenware,Pet Food,Soap}',
    pg_temp.lines('
        Introduce the new product line.
        Launch the spring collection.
        Win new customers.
        Six weeks, mostly online ads.
        Social media, print and shops.'),
    pg_temp.lines('
        Define the target audience
        Set the campaign budget and goals
        Agree on the main message and slogan
        Plan the product photo shoot
        Hold the product photo shoot
        Create the publishing calendar
        Set up visitor tracking for the campaign
        Send samples to journalists
        Brief the shop staff
        Launch the campaign
        Review the results after the first week
        Write the final campaign report'),
    pg_temp.lines('
        launch video
        product brochure
        press release
        landing page
        newsletter announcement
        Instagram posts
        Facebook ads
        search ads
        YouTube ad
        radio spot
        magazine ad
        bus stop poster
        shop window display
        shelf labels
        flyer
        discount voucher
        prize draw
        blog article
        customer interview
        trade fair banner
        product packaging sticker
        influencer kit'),
    pg_temp.lines('
        Write the briefing for the %s
        Collect ideas for the %s
        Write the text for the %s
        Design the %s
        Review the first draft of the %s
        Revise the %s
        Get legal approval for the %s
        Get final sign-off for the %s
        Publish or distribute the %s
        Measure the results of the %s')
),
(
    '{Warehouse upgrade,Warehouse layout,Warehouse refit}',
    '{Wholesale,Furniture,Auto Parts,Timber,Books,Tools,Electronics,Sports}',
    pg_temp.lines('
        Pick orders faster.
        Add barcode scanning.
        Make room for more stock.
        One area at a time.
        Deliveries continue as normal.'),
    pg_temp.lines('
        Measure how long picking an order takes today
        Count the full stock
        Draw the new floor plan
        Choose the barcode scanners
        Order the new shelving
        Set up the warehouse software
        Print the barcode labels
        Train the shift leads on the scanners
        Train all pickers on the scanners
        Pass the safety inspection
        Switch to the new picking process
        Compare picking times before and after'),
    pg_temp.lines('
        receiving bay
        loading dock
        returns area
        packing stations
        aisle A
        aisle B
        aisle C
        aisle D
        aisle E
        aisle F
        bulk storage area
        small parts shelves
        high racks
        oversized goods area
        fragile goods area
        locked storage room
        damaged goods area
        packaging material store
        forklift charging area
        quality control area
        overflow storage
        dispatch area'),
    pg_temp.lines('
        Photograph and measure the %s
        Plan the new layout of the %s
        Review the %s plan with the shift leads
        Clear out the %s
        Repair the floor in the %s
        Mark the walkways in the %s
        Set up the new equipment in the %s
        Put up signs and labels in the %s
        Move the stock back into the %s
        Do a safety walk through the %s')
),
(
    '{Employee handbook,Handbook update,Policy review}',
    '{Hotel,Hospital,Logistics,Construction,Markets,Software,Care,Foods}',
    pg_temp.lines('
        Rewrite it in plain language.
        Match current employment law.
        One handbook instead of many files.
        Update the outdated rules.
        Online and in print.'),
    pg_temp.lines('
        Collect all existing policy documents
        Ask staff which rules are unclear
        Agree on the table of contents
        Hire an employment lawyer
        Write the style guide
        Write the welcome message
        Send the full draft to the works council
        Proofread the full handbook
        Translate the handbook
        Print the handbook
        Publish the handbook on the intranet
        Collect the signed confirmations from staff'),
    pg_temp.lines('
        working hours
        overtime
        holiday
        sick leave
        parental leave
        remote work
        business travel
        expenses
        company cars
        dress code
        workplace safety
        data protection
        social media
        use of company devices
        equal treatment
        harassment
        complaints
        performance reviews
        training budget
        bonus payments
        notice periods
        gifts from suppliers'),
    pg_temp.lines('
        Review the rules on %s
        Check the law on %s
        Ask managers about %s
        Draft the rules on %s
        Discuss %s with HR
        Legal check: %s
        Revise the rules on %s
        Add examples for %s
        Get approval for the rules on %s
        Brief team leads on %s')
);

-- Every possible task of each type. "phase" is how far into the project the
-- task is done, from 0 (first) to 1 (last).
CREATE TEMP TABLE seed_steps ON COMMIT DROP AS
SELECT type, true AS milestone, m.text AS description,
       (m.i - 1)::float8 / (cardinality(milestones) - 1) AS phase
FROM seed_types, unnest(milestones) WITH ORDINALITY AS m(text, i)
UNION ALL
SELECT type, false, format(s.text, p.text),
       0.1 + 0.8 * (s.i - 1 + pg_temp.rnd('part ' || p.text)) / cardinality(steps)
FROM seed_types, unnest(parts) AS p(text), unnest(steps) WITH ORDINALITY AS s(text, i);

-- 200 different selections per type. A project takes the first tasks of one of
-- them. Milestones tend to come first, so small projects get the main steps.
CREATE TEMP TABLE seed_selections ON COMMIT DROP AS
SELECT type, selection, description, phase,
       row_number() OVER (
           PARTITION BY type, selection
           ORDER BY pg_temp.rnd(selection || ' ' || description) * CASE WHEN milestone THEN 0.08 ELSE 1 END, description
       ) AS i
FROM seed_steps, generate_series(0, 199) AS selection;

CREATE INDEX ON seed_selections (type, selection, i);
ANALYZE seed_selections;

-- Names are counted through instead of picked, so that no two projects get the
-- same one. 7919 is a prime that shares no factor with the number of names, so
-- each comes up once, in a mixed order, before any repeats as "phase 2".
CREATE TEMP TABLE seed_names ON COMMIT DROP AS
SELECT n, t.type,
       titles[1 + name_no / (cardinality(brands) * cardinality(trades))]
           || ' for ' || brands[1 + name_no % cardinality(brands)]
           || ' ' || trades[1 + name_no / cardinality(brands) % cardinality(trades)]
           || CASE WHEN turn >= names THEN ', phase ' || turn / names + 1 ELSE '' END AS name
FROM (SELECT '{Alder,Amber,Ashford,Aspen,Barley,Bellamy,Birch,Blackwood,Bramble,Briar,Calder,Cedar,Clover,Copper,Coral,Corbett,Dalton,Drake,Ebony,Elmwood,Ember,Falcon,Fenwick,Fern,Finch,Flint,Foxglove,Garnet,Ginger,Granite,Harbour,Hartley,Hawthorn,Hazel,Heron,Holly,Indigo,Iris,Ivy,Jasper,Juniper,Kestrel,Larkin,Laurel,Linden,Lotus,Magnolia,Maple,Marlow,Meadow,Merritt,Moss,Nettle,Nutmeg,Oakley,Olive,Orchard,Osprey,Otter,Pebble,Pemberton,Poppy,Quarry,Raven,Robin,Rowan,Saffron,Sage,Sparrow,Sterling,Summit,Swift,Tansy,Thistle,Tilbury,Tulip,Violet,Walnut,Willow,Winslow}'::text[] AS brands,
             (SELECT count(*)::int FROM seed_types) AS types) AS lists,
     generate_series(1, :projects) AS n,
     LATERAL (SELECT * FROM seed_types WHERE type = (n - 1) % types) AS t,
     LATERAL (SELECT (n - 1) / types AS turn) AS u,
     LATERAL (SELECT cardinality(titles) * cardinality(brands) * cardinality(trades) AS names) AS c,
     LATERAL (SELECT (turn::bigint * 7919 % names)::int AS name_no) AS o;

-- Projects started within the last two years, more of them recently. Most have
-- a few tasks, some have none and a few have hundreds.
CREATE TEMP TABLE seed_projects ON COMMIT DROP AS
SELECT n,
       md5('seed project ' || n)::uuid AS id,
       type,
       floor(pg_temp.rnd('selection ' || n) * 200)::int AS selection,
       name,
       CASE WHEN pg_temp.rnd('described ' || n) < 0.3 THEN ''
            ELSE pg_temp.pick(descriptions, 'description ' || n)
       END AS description,
       now() - days_old * interval '1 day' AS created_at,
       days_planned,
       -- How far the work has got: a bit ahead of or behind plan, and one
       -- project in ten has stalled.
       least(days_old / days_planned * (0.75 + 0.5 * pg_temp.rnd('pace ' || n)),
             CASE WHEN pg_temp.rnd('stalled ' || n) < 0.1 THEN pg_temp.rnd('stalled at ' || n) END) AS progress,
       task_count
FROM seed_names JOIN seed_types USING (type),
     LATERAL (SELECT pg_temp.rnd('project size ' || n) AS size, pg_temp.rnd('project spread ' || n) AS spread) AS r,
     LATERAL (SELECT CASE
                  WHEN size < 0.10 THEN 0
                  WHEN size < 0.85 THEN 1 + floor(spread * 10)
                  WHEN size < 0.99 THEN 11 + floor(spread * 50)
                  ELSE 100 + floor(spread * 130)
              END::int AS task_count) AS k,
     LATERAL (SELECT 730 * power(pg_temp.rnd('project age ' || n), 2) AS days_old,
                     30 + 150 * pg_temp.rnd('project length ' || n) + task_count AS days_planned) AS d;

INSERT INTO projects (id, name, description, created_at, updated_at)
SELECT id, name, description, created_at, created_at + pg_temp.rnd('project update ' || n) * (now() - created_at)
FROM seed_projects
ON CONFLICT DO NOTHING; -- already seeded, or you have a project with that name

-- Tasks are done in order: a website is never launched before it is built.
-- Four in five have a due date, which follows the plan of the project, so
-- projects that are behind have overdue tasks.
INSERT INTO tasks (id, project_id, description, due_date, status, created_at, updated_at)
SELECT md5('seed task ' || key)::uuid,
       project_id,
       description,
       CASE WHEN pg_temp.rnd('has due ' || key) < 0.8
            THEN ((project_created_at + (phase * days_planned + 3) * interval '1 day') AT TIME ZONE 'UTC')::date
       END,
       status,
       created_at,
       CASE WHEN status = 'open' THEN created_at
            ELSE created_at + pg_temp.rnd('task update ' || key) * (now() - created_at)
       END
FROM (
    SELECT p.id AS project_id, p.created_at AS project_created_at, p.days_planned, s.phase, s.description, k.key,
           CASE
               WHEN s.phase < p.progress THEN 'done'
               WHEN s.phase < p.progress + 0.08 THEN 'in_progress'
               ELSE 'open'
           END AS status,
           -- Written down some time before the work on it starts.
           p.created_at + pg_temp.rnd('task age ' || k.key)
               * least(s.phase * p.days_planned * interval '1 day', now() - p.created_at) AS created_at
    FROM seed_projects AS p JOIN projects USING (id)
         JOIN seed_selections AS s ON s.type = p.type AND s.selection = p.selection AND s.i <= p.task_count,
         LATERAL (SELECT p.n || '-' || s.i AS key) AS k
) AS seed_tasks
ON CONFLICT (id) DO NOTHING;

-- The rule is projectStatus in internal/service/status.go.
UPDATE projects SET status = new.status
FROM (SELECT p.id, CASE WHEN count(t.id) > 0 AND bool_and(t.status = 'done') THEN 'completed' ELSE 'pending' END AS status
      FROM seed_projects AS p LEFT JOIN tasks AS t ON t.project_id = p.id
      GROUP BY p.id) AS new
WHERE projects.id = new.id AND projects.status <> new.status;

COMMIT;

ANALYZE projects, tasks;

SELECT (SELECT count(*) FROM projects) AS projects, (SELECT count(*) FROM tasks) AS tasks;
