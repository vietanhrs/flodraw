-- Seed local/demo catalog data from flodesk-draw src/data/categories.ts and src/data/templates.ts.
-- Category "all" is intentionally omitted because it is a UI-only filter.

BEGIN;

WITH seed(slug, name, sort_order, is_active) AS (
  VALUES
    ('share-news', 'Share news', 1, true),
    ('welcome', 'Welcome', 2, true),
    ('make-money', 'Make money', 3, true),
    ('say-thanks', 'Say thanks', 4, true),
    ('inspire', 'Inspire', 5, true),
    ('plain-text', 'Plain text', 6, true)
)
INSERT INTO categories (slug, name, sort_order, is_active)
SELECT slug, name, sort_order, is_active FROM seed
ON CONFLICT (slug) DO UPDATE
SET name = EXCLUDED.name,
    sort_order = EXCLUDED.sort_order,
    is_active = EXCLUDED.is_active,
    updated_at = now();

WITH seed(slug, category_slug, name, description, initial_page_data, initial_page_data_version, preview_html, sort_order, is_active) AS (
  VALUES
    ('bold-sale-announcement', 'make-money', 'Bold sale announcement', NULL::text, $flodraw_data_1${"backgroundColor":"#1a1411","paddingX":0,"paddingY":0,"rows":[{"id":"tpl-sale-hero","backgroundColor":"#1a1411","paddingX":64,"paddingY":96,"marginY":0,"columnsCount":1,"columnWidths":[1],"columnGap":24,"columns":[[{"id":"tpl-sale-pill","type":"paragraph","text":"BLACK FRIDAY","color":"#c9aa81","fontSize":12,"fontWeight":700,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"left","lineHeight":1.4},{"id":"tpl-sale-heading","type":"heading","text":"70% OFF","level":1,"color":"#f8c97a","fontSize":104,"fontWeight":900,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"left","letterSpacing":0},{"id":"tpl-sale-copy","type":"paragraph","text":"Our biggest sale of the year. Everything in store is marked down through midnight Sunday.","color":"#f4ece1","fontSize":17,"fontWeight":400,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"left","lineHeight":1.7},{"id":"tpl-sale-button","type":"button","label":"Shop the sale","href":"#","backgroundColor":"#f8c97a","textColor":"#1a1411","paddingX":36,"paddingY":18,"radius":0,"fontSize":13,"align":"left","letterSpacing":1},{"id":"tpl-sale-footer","type":"paragraph","text":"USE CODE BLACK70 AT CHECKOUT","color":"#8f7f70","fontSize":11,"fontWeight":600,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"left","lineHeight":1.5}]]}]}$flodraw_data_1$::jsonb, 1, $flodraw_tpl_1$<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<title>Bold sale announcement</title>
<style>
  html, body { margin: 0; overflow: hidden; }
  body {
    font-family: 'Helvetica Neue', Arial, sans-serif;
    background: #1a1411;
    color: #f4ece1;
    width: 600px;
    height: 785px;
    box-sizing: border-box;
    padding: 96px 64px 80px;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
  }
  .pill { font-size: 12px; letter-spacing: 6px; text-transform: uppercase; opacity: 0.7; margin: 0 0 24px; }
  h1 { font-size: 132px; font-weight: 900; letter-spacing: -5px; line-height: 0.86; margin: 0; color: #f8c97a; }
  p { font-size: 17px; line-height: 1.7; max-width: 400px; margin: 36px 0 0; opacity: 0.85; }
  .cta { display: inline-block; background: #f8c97a; color: #1a1411; padding: 18px 36px; text-decoration: none; font-weight: 700; letter-spacing: 1.5px; font-size: 13px; text-transform: uppercase; margin-top: 44px; }
  .footer { font-size: 11px; letter-spacing: 3px; text-transform: uppercase; opacity: 0.4; }
</style>
</head>
<body>
  <div>
    <p class="pill">Black Friday</p>
    <h1>70%<br/>OFF</h1>
    <p>Our biggest sale of the year. Everything in store is marked down through midnight Sunday.</p>
    <a href="#" class="cta">Shop the sale</a>
  </div>
  <div class="footer">Use code BLACK70 at checkout</div>
</body>
</html>$flodraw_tpl_1$::text, 1, true),
    ('welcome-to-the-family', 'welcome', 'Welcome to the family', NULL::text, $flodraw_data_2${"backgroundColor":"#f4ede3","paddingX":0,"paddingY":0,"rows":[{"id":"tpl-welcome-hero","backgroundColor":"#f4ede3","paddingX":72,"paddingY":80,"marginY":0,"columnsCount":1,"columnWidths":[1],"columnGap":24,"columns":[[{"id":"tpl-welcome-mark","type":"paragraph","text":"WELCOME","color":"#8a7665","fontSize":13,"fontWeight":600,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"center","lineHeight":1.5},{"id":"tpl-welcome-title","type":"heading","text":"Hello, lovely friend.","level":1,"color":"#2a201b","fontSize":72,"fontWeight":400,"fontFamily":"Georgia, Times New Roman, serif","align":"center","letterSpacing":0},{"id":"tpl-welcome-rule","type":"divider","color":"#b8a896","thickness":1,"widthPct":12},{"id":"tpl-welcome-copy","type":"paragraph","text":"I'm so glad you're here. This little corner of the internet is where I share studio notes, slow living rituals, and the occasional recipe.","color":"#5a4a40","fontSize":16,"fontWeight":400,"fontFamily":"Georgia, Times New Roman, serif","align":"center","lineHeight":1.85},{"id":"tpl-welcome-copy-2","type":"paragraph","text":"Pour yourself something warm and stay a while.","color":"#5a4a40","fontSize":16,"fontWeight":400,"fontFamily":"Georgia, Times New Roman, serif","align":"center","lineHeight":1.85},{"id":"tpl-welcome-button","type":"button","label":"Read the journal","href":"#","backgroundColor":"#f4ede3","textColor":"#3a2f29","paddingX":40,"paddingY":16,"radius":0,"fontSize":12,"align":"center","letterSpacing":2},{"id":"tpl-welcome-signature","type":"paragraph","text":"with love, Mira","color":"#6a5648","fontSize":18,"fontWeight":400,"fontFamily":"Georgia, Times New Roman, serif","align":"center","lineHeight":1.6}]]}]}$flodraw_data_2$::jsonb, 1, $flodraw_tpl_2$<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<title>Welcome to the family</title>
<style>
  html, body { margin: 0; overflow: hidden; }
  body {
    font-family: 'Georgia', 'Times New Roman', serif;
    background: #f4ede3;
    color: #3a2f29;
    width: 600px;
    height: 785px;
    box-sizing: border-box;
    padding: 80px 72px;
    text-align: center;
  }
  .mark { font-size: 13px; letter-spacing: 8px; text-transform: uppercase; font-family: 'Helvetica Neue', Arial, sans-serif; color: #8a7665; }
  h1 { font-family: 'Georgia', serif; font-style: italic; font-size: 72px; font-weight: 400; line-height: 1.05; margin: 56px 0 32px; color: #2a201b; }
  .rule { width: 48px; height: 1px; background: #b8a896; margin: 28px auto; border: 0; }
  p { font-size: 16px; line-height: 1.85; max-width: 380px; margin: 0 auto 36px; color: #5a4a40; }
  .cta { display: inline-block; background: transparent; color: #3a2f29; border: 1px solid #3a2f29; padding: 16px 40px; text-decoration: none; font-family: 'Helvetica Neue', Arial, sans-serif; font-size: 12px; letter-spacing: 3px; text-transform: uppercase; margin-top: 24px; }
  .signature { margin-top: 56px; font-style: italic; font-size: 18px; color: #6a5648; }
</style>
</head>
<body>
  <div class="mark">Welcome</div>
  <h1>Hello,<br/>lovely&nbsp;friend.</h1>
  <hr class="rule" />
  <p>I'm so glad you're here. This little corner of the internet is where I share studio notes, slow living rituals, and the occasional recipe.</p>
  <p>Pour yourself something warm and stay a while.</p>
  <a href="#" class="cta">Read the journal</a>
  <div class="signature">— with love, Mira</div>
</body>
</html>$flodraw_tpl_2$::text, 2, true),
    ('spring-newsletter', 'share-news', 'Spring newsletter', NULL::text, $flodraw_data_3${"backgroundColor":"#ffffff","paddingX":0,"paddingY":0,"rows":[{"id":"tpl-spring-header","backgroundColor":"#ffffff","paddingX":64,"paddingY":56,"marginY":0,"columnsCount":1,"columnWidths":[1],"columnGap":24,"columns":[[{"id":"tpl-spring-logo","type":"heading","text":"The Atelier","level":2,"color":"#1f1f1f","fontSize":34,"fontWeight":700,"fontFamily":"Georgia, Times New Roman, serif","align":"left","letterSpacing":0},{"id":"tpl-spring-meta","type":"paragraph","text":"ISSUE 14 / SPRING","color":"#6a6a6a","fontSize":11,"fontWeight":600,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"left","lineHeight":1.4},{"id":"tpl-spring-rule","type":"divider","color":"#1f1f1f","thickness":2,"widthPct":100},{"id":"tpl-spring-title","type":"heading","text":"Slow mornings, small wins, and a studio update.","level":2,"color":"#1f1f1f","fontSize":38,"fontWeight":500,"fontFamily":"Georgia, Times New Roman, serif","align":"left","letterSpacing":0},{"id":"tpl-spring-lede","type":"paragraph","text":"A round-up of what we have been making, reading, and obsessing over this season.","color":"#404040","fontSize":15,"fontWeight":400,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"left","lineHeight":1.7}]]},{"id":"tpl-spring-stories","backgroundColor":"#ffffff","paddingX":64,"paddingY":28,"marginY":0,"columnsCount":2,"columnWidths":[1,1],"columnGap":28,"columns":[[{"id":"tpl-spring-cat-1","type":"paragraph","text":"STUDIO NOTES","color":"#a06d3a","fontSize":10,"fontWeight":700,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"left","lineHeight":1.4},{"id":"tpl-spring-story-1","type":"heading","text":"A new collection in linen","level":3,"color":"#1f1f1f","fontSize":18,"fontWeight":500,"fontFamily":"Georgia, Times New Roman, serif","align":"left","letterSpacing":0},{"id":"tpl-spring-blurb-1","type":"paragraph","text":"Seven everyday pieces in undyed European linen, made in small runs to order.","color":"#555555","fontSize":13,"fontWeight":400,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"left","lineHeight":1.65}],[{"id":"tpl-spring-cat-2","type":"paragraph","text":"READING","color":"#a06d3a","fontSize":10,"fontWeight":700,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"left","lineHeight":1.4},{"id":"tpl-spring-story-2","type":"heading","text":"Three books on quiet","level":3,"color":"#1f1f1f","fontSize":18,"fontWeight":500,"fontFamily":"Georgia, Times New Roman, serif","align":"left","letterSpacing":0},{"id":"tpl-spring-blurb-2","type":"paragraph","text":"Slim volumes from our shelf to yours for the in-between hours of the day.","color":"#555555","fontSize":13,"fontWeight":400,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"left","lineHeight":1.65}]]},{"id":"tpl-spring-cta-row","backgroundColor":"#ffffff","paddingX":64,"paddingY":36,"marginY":0,"columnsCount":1,"columnWidths":[1],"columnGap":24,"columns":[[{"id":"tpl-spring-button","type":"button","label":"Read the full issue","href":"#","backgroundColor":"#1f1f1f","textColor":"#ffffff","paddingX":24,"paddingY":16,"radius":0,"fontSize":12,"align":"center","letterSpacing":2}]]}]}$flodraw_data_3$::jsonb, 1, $flodraw_tpl_3$<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<title>Spring newsletter</title>
<style>
  html, body { margin: 0; overflow: hidden; }
  body {
    font-family: 'Helvetica Neue', Arial, sans-serif;
    background: #ffffff;
    color: #1f1f1f;
    width: 600px;
    height: 785px;
    box-sizing: border-box;
    padding: 56px 64px;
  }
  .masthead { display: flex; align-items: baseline; justify-content: space-between; border-bottom: 2px solid #1f1f1f; padding-bottom: 18px; }
  .logo { font-family: 'Georgia', serif; font-size: 34px; font-weight: 700; letter-spacing: -0.5px; }
  .meta { font-size: 11px; letter-spacing: 2px; text-transform: uppercase; color: #6a6a6a; }
  h2 { font-family: 'Georgia', serif; font-size: 38px; font-weight: 500; line-height: 1.15; margin: 36px 0 12px; }
  .lede { font-size: 15px; line-height: 1.7; color: #404040; margin: 0 0 32px; }
  .cols { display: flex; gap: 28px; border-top: 1px solid #e0ddd6; padding-top: 28px; }
  .col { flex: 1; }
  .cat { font-size: 10px; letter-spacing: 2.5px; text-transform: uppercase; color: #a06d3a; margin: 0 0 8px; }
  h3 { font-family: 'Georgia', serif; font-size: 18px; font-weight: 500; line-height: 1.3; margin: 0 0 10px; }
  .blurb { font-size: 13px; line-height: 1.65; color: #555; margin: 0; }
  .cta { display: block; text-align: center; background: #1f1f1f; color: #fff; padding: 16px; text-decoration: none; font-size: 12px; letter-spacing: 3px; text-transform: uppercase; font-weight: 600; margin-top: 36px; }
</style>
</head>
<body>
  <div class="masthead">
    <div class="logo">The Atelier</div>
    <div class="meta">Issue 14 · Spring</div>
  </div>
  <h2>Slow mornings, small wins, and a studio update.</h2>
  <p class="lede">A round-up of what we have been making, reading, and obsessing over this season.</p>
  <div class="cols">
    <div class="col">
      <p class="cat">Studio notes</p>
      <h3>A new collection in linen</h3>
      <p class="blurb">Seven everyday pieces in undyed European linen, made in small runs to order.</p>
    </div>
    <div class="col">
      <p class="cat">Reading</p>
      <h3>Three books on quiet</h3>
      <p class="blurb">Slim volumes from our shelf to yours — for the in-between hours of the day.</p>
    </div>
  </div>
  <a href="#" class="cta">Read the full issue</a>
</body>
</html>$flodraw_tpl_3$::text, 3, true),
    ('thank-you-note', 'say-thanks', 'Thank you note', NULL::text, $flodraw_data_4${"backgroundColor":"#ece4d6","paddingX":0,"paddingY":0,"rows":[{"id":"tpl-thanks-hero","backgroundColor":"#ece4d6","paddingX":72,"paddingY":100,"marginY":0,"columnsCount":1,"columnWidths":[1],"columnGap":24,"columns":[[{"id":"tpl-thanks-title","type":"heading","text":"thank you","level":1,"color":"#2a201b","fontSize":86,"fontWeight":400,"fontFamily":"Georgia, Times New Roman, serif","align":"center","letterSpacing":0},{"id":"tpl-thanks-sub","type":"paragraph","text":"FOR BEING HERE","color":"#6a5849","fontSize":13,"fontWeight":700,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"center","lineHeight":1.5},{"id":"tpl-thanks-copy","type":"paragraph","text":"Your support means more than you know. Every order, message, and share helps keep this small studio going.","color":"#4a3d34","fontSize":16,"fontWeight":400,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"center","lineHeight":1.85},{"id":"tpl-thanks-code","type":"paragraph","text":"As a little token, here is a code for 15% off your next order: STAY15","color":"#4a3d34","fontSize":16,"fontWeight":400,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"center","lineHeight":1.85},{"id":"tpl-thanks-signoff","type":"paragraph","text":"with gratitude,","color":"#5a4838","fontSize":22,"fontWeight":400,"fontFamily":"Georgia, Times New Roman, serif","align":"center","lineHeight":1.5},{"id":"tpl-thanks-name","type":"paragraph","text":"THE ATELIER TEAM","color":"#8a7665","fontSize":11,"fontWeight":700,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"center","lineHeight":1.5}]]}]}$flodraw_data_4$::jsonb, 1, $flodraw_tpl_4$<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<title>Thank you</title>
<style>
  html, body { margin: 0; overflow: hidden; }
  body {
    font-family: 'Helvetica Neue', Arial, sans-serif;
    background: #ece4d6;
    color: #322821;
    width: 600px;
    height: 785px;
    box-sizing: border-box;
    padding: 100px 72px;
    text-align: center;
  }
  .leaf { width: 64px; height: 64px; margin: 0 auto 36px; opacity: 0.7; }
  .leaf svg { width: 100%; height: 100%; }
  h1 { font-family: 'Georgia', 'Times New Roman', serif; font-style: italic; font-size: 86px; font-weight: 400; line-height: 1; margin: 0; color: #2a201b; letter-spacing: -1.5px; }
  .sub { font-size: 13px; letter-spacing: 6px; text-transform: uppercase; margin: 32px 0 24px; color: #6a5849; }
  p { font-size: 16px; line-height: 1.85; max-width: 360px; margin: 0 auto 28px; color: #4a3d34; }
  .signoff { font-family: 'Georgia', serif; font-style: italic; font-size: 22px; color: #5a4838; margin-top: 48px; }
  .name { font-family: 'Helvetica Neue', Arial, sans-serif; font-size: 11px; letter-spacing: 4px; text-transform: uppercase; color: #8a7665; margin-top: 8px; }
</style>
</head>
<body>
  <div class="leaf">
    <svg viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg">
      <path d="M32 6 C44 18 50 30 50 42 C50 52 42 58 32 58 C22 58 14 52 14 42 C14 30 20 18 32 6 Z" stroke="#6a5849" stroke-width="1.5" />
      <path d="M32 14 L32 56" stroke="#6a5849" stroke-width="1" />
    </svg>
  </div>
  <h1>thank&nbsp;you</h1>
  <div class="sub">For being here</div>
  <p>Your support means more than you know. Every order, message, and share helps keep this small studio going.</p>
  <p>As a little token, here is a code for 15% off your next order: <strong>STAY15</strong></p>
  <div class="signoff">with gratitude,</div>
  <div class="name">The Atelier Team</div>
</body>
</html>$flodraw_tpl_4$::text, 4, true),
    ('find-your-light', 'inspire', 'Find your light', NULL::text, $flodraw_data_5${"backgroundColor":"#faf6ef","paddingX":0,"paddingY":0,"rows":[{"id":"tpl-light-top","backgroundColor":"#faf6ef","paddingX":64,"paddingY":80,"marginY":0,"columnsCount":1,"columnWidths":[1],"columnGap":24,"columns":[[{"id":"tpl-light-label","type":"paragraph","text":"A MONDAY NOTE","color":"#a08c75","fontSize":12,"fontWeight":700,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"left","lineHeight":1.5},{"id":"tpl-light-quote","type":"quote","text":"Almost everything will work again if you unplug it for a few minutes, including you.","author":"Anne Lamott","color":"#2a241f","fontSize":42,"fontFamily":"Georgia, Times New Roman, serif","align":"left"},{"id":"tpl-light-link","type":"button","label":"Read this week","href":"#","backgroundColor":"#faf6ef","textColor":"#2a241f","paddingX":0,"paddingY":8,"radius":0,"fontSize":13,"align":"left","letterSpacing":2},{"id":"tpl-light-issue","type":"paragraph","text":"NO. 042","color":"#b0a08c","fontSize":11,"fontWeight":700,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"right","lineHeight":1.4}]]}]}$flodraw_data_5$::jsonb, 1, $flodraw_tpl_5$<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<title>Find your light</title>
<style>
  html, body { margin: 0; overflow: hidden; }
  body {
    font-family: 'Helvetica Neue', Arial, sans-serif;
    background: #faf6ef;
    color: #2a241f;
    width: 600px;
    height: 785px;
    box-sizing: border-box;
    padding: 80px 64px;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
  }
  .top { font-size: 12px; letter-spacing: 5px; text-transform: uppercase; color: #a08c75; }
  .quote-mark { font-family: 'Georgia', serif; font-size: 140px; line-height: 1; color: #e3d3b8; margin: 0; height: 60px; overflow: hidden; }
  blockquote { font-family: 'Georgia', 'Times New Roman', serif; font-style: italic; font-size: 42px; font-weight: 400; line-height: 1.25; margin: 0; color: #2a241f; letter-spacing: -0.5px; }
  cite { display: block; font-family: 'Helvetica Neue', Arial, sans-serif; font-style: normal; font-size: 12px; letter-spacing: 4px; text-transform: uppercase; color: #8a7665; margin-top: 36px; }
  .cta { font-family: 'Helvetica Neue', Arial, sans-serif; font-size: 13px; letter-spacing: 3px; text-transform: uppercase; color: #2a241f; text-decoration: none; border-bottom: 1px solid #2a241f; padding-bottom: 6px; align-self: flex-start; }
  .bottom { display: flex; align-items: flex-end; justify-content: space-between; }
  .issue { font-size: 11px; letter-spacing: 3px; text-transform: uppercase; color: #b0a08c; }
</style>
</head>
<body>
  <div class="top">A Monday Note</div>
  <div>
    <p class="quote-mark">"</p>
    <blockquote>
      Almost everything will work again if you unplug it for a few minutes — including you.
      <cite>— Anne Lamott</cite>
    </blockquote>
  </div>
  <div class="bottom">
    <a href="#" class="cta">Read this week</a>
    <div class="issue">No. 042</div>
  </div>
</body>
</html>$flodraw_tpl_5$::text, 5, true),
    ('quick-update', 'plain-text', 'Quick update', NULL::text, $flodraw_data_6${"backgroundColor":"#ffffff","paddingX":0,"paddingY":0,"rows":[{"id":"tpl-quick-letter","backgroundColor":"#ffffff","paddingX":96,"paddingY":96,"marginY":0,"columnsCount":1,"columnWidths":[1],"columnGap":24,"columns":[[{"id":"tpl-quick-date","type":"paragraph","text":"FRIDAY, MAY 10","color":"#8a8a8a","fontSize":12,"fontWeight":600,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"left","lineHeight":1.5},{"id":"tpl-quick-title","type":"heading","text":"A quick note from my desk","level":2,"color":"#1a1a1a","fontSize":22,"fontWeight":500,"fontFamily":"Georgia, Times New Roman, serif","align":"left","letterSpacing":0},{"id":"tpl-quick-hi","type":"paragraph","text":"Hi friend,","color":"#2a2a2a","fontSize":16,"fontWeight":400,"fontFamily":"Georgia, Times New Roman, serif","align":"left","lineHeight":1.8},{"id":"tpl-quick-body-1","type":"paragraph","text":"I wanted to write a short letter instead of the usual newsletter this week. No pictures, no buttons, just a few honest thoughts about what I have been working on.","color":"#2a2a2a","fontSize":16,"fontWeight":400,"fontFamily":"Georgia, Times New Roman, serif","align":"left","lineHeight":1.8},{"id":"tpl-quick-body-2","type":"paragraph","text":"The new project is taking longer than I expected, but that has turned out to be a gift. Slowing down has surfaced ideas that the deadline version of me would have missed.","color":"#2a2a2a","fontSize":16,"fontWeight":400,"fontFamily":"Georgia, Times New Roman, serif","align":"left","lineHeight":1.8},{"id":"tpl-quick-body-3","type":"paragraph","text":"If you ever feel like writing back, I read everything. Just hit reply.","color":"#2a2a2a","fontSize":16,"fontWeight":400,"fontFamily":"Georgia, Times New Roman, serif","align":"left","lineHeight":1.8},{"id":"tpl-quick-signoff","type":"paragraph","text":"Warmly, Mira","color":"#1a1a1a","fontSize":16,"fontWeight":400,"fontFamily":"Georgia, Times New Roman, serif","align":"left","lineHeight":1.8},{"id":"tpl-quick-pen","type":"paragraph","text":"SENT FROM A QUIET MORNING","color":"#8a8a8a","fontSize":11,"fontWeight":600,"fontFamily":"Helvetica Neue, Arial, sans-serif","align":"left","lineHeight":1.4}]]}]}$flodraw_data_6$::jsonb, 1, $flodraw_tpl_6$<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<title>Quick update</title>
<style>
  html, body { margin: 0; overflow: hidden; }
  body {
    font-family: 'Georgia', 'Times New Roman', serif;
    background: #ffffff;
    color: #1a1a1a;
    width: 600px;
    height: 785px;
    box-sizing: border-box;
    padding: 96px 96px 80px;
  }
  .date { font-family: 'Helvetica Neue', Arial, sans-serif; font-size: 12px; letter-spacing: 2px; text-transform: uppercase; color: #8a8a8a; margin: 0 0 32px; }
  h1 { font-size: 22px; font-weight: 500; margin: 0 0 28px; }
  p { font-size: 16px; line-height: 1.8; margin: 0 0 18px; color: #2a2a2a; }
  a { color: inherit; }
  .signoff { margin-top: 40px; }
  .pen { font-family: 'Helvetica Neue', Arial, sans-serif; font-size: 11px; letter-spacing: 2px; text-transform: uppercase; color: #8a8a8a; margin-top: 36px; }
</style>
</head>
<body>
  <p class="date">Friday, May 10</p>
  <h1>A quick note from my desk —</h1>
  <p>Hi friend,</p>
  <p>I wanted to write a short letter instead of the usual newsletter this week. No pictures, no buttons — just a few honest thoughts about what I have been working on.</p>
  <p>The new project is taking longer than I expected, but that has turned out to be a gift. Slowing down has surfaced ideas that the deadline version of me would have steamrolled.</p>
  <p>If you ever feel like writing back, I read everything. Just hit reply.</p>
  <div class="signoff">Warmly,<br/>Mira</div>
  <p class="pen">Sent from a quiet morning</p>
</body>
</html>$flodraw_tpl_6$::text, 6, true)
)
INSERT INTO templates (
  slug, category_id, name, description,
  initial_page_data, initial_page_data_version, preview_html,
  sort_order, is_active
)
SELECT
  seed.slug,
  categories.id,
  seed.name,
  seed.description,
  seed.initial_page_data,
  seed.initial_page_data_version,
  seed.preview_html,
  seed.sort_order,
  seed.is_active
FROM seed
JOIN categories ON categories.slug = seed.category_slug
ON CONFLICT (slug) DO UPDATE
SET category_id = EXCLUDED.category_id,
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    initial_page_data = EXCLUDED.initial_page_data,
    initial_page_data_version = EXCLUDED.initial_page_data_version,
    preview_html = EXCLUDED.preview_html,
    sort_order = EXCLUDED.sort_order,
    is_active = EXCLUDED.is_active,
    updated_at = now();

COMMIT;
