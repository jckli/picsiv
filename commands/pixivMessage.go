package commands

import (
	"fmt"
	"math/rand"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/snowflake/v2"

	"github.com/jckli/picsiv/dbot"
	"github.com/jckli/picsiv/utils"
)

var (
	artworkPattern  = regexp.MustCompile(`artworks/(\d+)`)
	illustIDPattern = regexp.MustCompile(`illust_id=(\d+)`)
	pagePattern     = regexp.MustCompile(`/(\d+)_p\d+`)
	numericPattern  = regexp.MustCompile(`^\d+$`)
	linkPattern     = regexp.MustCompile(`https?://[^\s]+\d`)
	userPattern     = regexp.MustCompile(`users/(\d+)`)
	memberPattern   = regexp.MustCompile(`member\.php\?id=(\d+)`)
)

func isValidURL(toTest string) bool {
	if toTest == "" {
		return false
	}
	u, err := url.Parse(toTest)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}

	return true
}

func pixivComponents(
	id, prevPage, nextPage, curPage, maxPage string,
) []discord.LayoutComponent {
	if maxPage == "1" || maxPage == "" {
		return nil
	}
	row := discord.NewActionRow().AddComponents(
		discord.NewDangerButton("", "/pixiv/"+id+"/page/"+prevPage).
			WithEmoji(discord.ComponentEmoji{Name: "◀"}).
			WithDisabled(prevPage == "-1"),
		discord.NewSecondaryButton(fmt.Sprintf("%s/%s", curPage, maxPage), "page-counter").
			WithDisabled(true),
		discord.NewSuccessButton("", "/pixiv/"+id+"/page/"+nextPage).
			WithEmoji(discord.ComponentEmoji{Name: "▶"}).
			WithDisabled(nextPage == "-1"),
	)
	return []discord.LayoutComponent{row}
}

func loadPixivPost(id string, b *dbot.Bot) (*utils.PixivPost, error) {
	return b.Cache.Load(id, func(id string) (*utils.PixivPost, error) {
		art, err := utils.RequestHibiApiIllust(id)
		if err != nil {
			return nil, fmt.Errorf("could not fetch Pixiv ID %s: %w", id, err)
		}
		parsed, ok := utils.ParseHibiApiIllust(art)
		if !ok {
			return nil, fmt.Errorf("could not parse Pixiv ID %s", id)
		}
		post := &utils.PixivPost{
			ParsedHibiApiIllust: parsed,
			Title:               art.Title,
			Author:              art.User.Name,
			Account:             art.User.Account,
			AuthorID:            art.User.ID,
			Avatar:              utils.ConvertPixivImage(art.User.ProfileImageUrls.Medium),
			Views:               art.TotalView,
			Bookmarks:           art.TotalBookmarks,
			Tags:                utils.FormatTags(art.Tags),
		}
		b.Cache.Add(id, post)
		return post, nil
	})
}

func artworkEmbed(id string, post *utils.PixivPost) discord.Embed {
	footer := post.Tags
	if footer == "" {
		footer = "Pixiv"
	}
	return discord.NewEmbed().
		WithAuthorName(fmt.Sprintf("%s (@%s)", post.Author, post.Account)).
		WithAuthorURL(fmt.Sprintf("https://www.pixiv.net/users/%d", post.AuthorID)).
		WithAuthorIcon(post.Avatar).
		WithTitle(post.Title).
		WithURL("https://www.pixiv.net/artworks/"+id).
		WithDescription(post.Caption).
		WithColor(0x0096fa).
		WithFooterText(footer).
		AddField("👀", strconv.Itoa(post.Views), true).
		AddField("🔖", strconv.Itoa(post.Bookmarks), true)
}

func PixivButtonHandler(e *handler.ComponentEvent, b *dbot.Bot) error {
	id, page := e.Vars["id"], e.Vars["page"]
	c, err := loadPixivPost(id, b)
	if err != nil {
		return err
	}
	if c.Nsfw {
		channel, ok := e.Channel().MessageChannel.(discord.GuildMessageChannel)
		if !ok || !channel.NSFW() {
			return fmt.Errorf("NSFW artwork requires an NSFW channel")
		}
	}
	pageInt, err := strconv.Atoi(page)
	if err != nil || pageInt < 1 || pageInt > len(c.Urls) {
		return fmt.Errorf("invalid Pixiv page %q", page)
	}
	embed := artworkEmbed(id, c).WithImage(c.Urls[pageInt-1])
	maxPage := len(c.Urls)
	prevPage := strconv.Itoa(pageInt - 1)
	nextPage := strconv.Itoa(pageInt + 1)
	maxPageStr := strconv.Itoa(maxPage)

	if pageInt == 1 {
		prevPage = "-1"
	}
	if pageInt == maxPage {
		nextPage = "-1"
	}

	components := pixivComponents(id, prevPage, nextPage, page, maxPageStr)

	return e.UpdateMessage(pixivUpdate(embed, components))
}

func ParseIllustID(input string) string {
	if match := artworkPattern.FindStringSubmatch(input); len(match) > 1 {
		return match[1]
	}
	if match := illustIDPattern.FindStringSubmatch(input); len(match) > 1 {
		return match[1]
	}
	if match := pagePattern.FindStringSubmatch(input); len(match) > 1 {
		return match[1]
	}
	input = strings.TrimSpace(input)
	if numericPattern.MatchString(input) {
		return input
	}
	return ""
}

func BuildPixivPost(id string, isNSFWChannel bool, b *dbot.Bot) (discord.Embed, *discord.File, []discord.LayoutComponent, error) {
	illust, err := loadPixivPost(id, b)
	if err != nil {
		return discord.Embed{}, nil, nil, err
	}
	if illust.Nsfw && !isNSFWChannel {
		embed := discord.NewEmbed().
			WithTitle("Error").
			WithDescription("This image is NSFW. Please resend the link in a NSFW channel to view this image.").
			WithColor(0xff524f)
		return embed, nil, nil, nil
	}

	embed := artworkEmbed(id, illust)
	if illust.Ugoira {
		animation, err := utils.UgoiraGIF(id)
		if err != nil {
			return discord.Embed{}, nil, nil, fmt.Errorf("could not convert Ugoira %s: %w", id, err)
		}
		file := discord.NewFile("ugoira.gif", "", animation)
		return embed.WithImage("attachment://ugoira.gif"), file, nil, nil
	}

	embed = embed.WithImage(illust.Urls[0])
	var components []discord.LayoutComponent
	if len(illust.Urls) > 1 {
		components = pixivComponents(id, "-1", "2", "1", strconv.Itoa(len(illust.Urls)))
	}

	return embed, nil, components, nil
}

func OnMessageCreate(e *events.MessageCreate, b *dbot.Bot) {
	if e.Message.Author.Bot || e.Message.Author.System {
		return
	}

	messageContent := e.Message.Content

	if strings.Contains(messageContent, "pixiv.net") &&
		strings.Contains(messageContent, "artworks") {
		urlRaw := linkPattern.FindString(messageContent)
		if !isValidURL(urlRaw) || strings.Contains(messageContent, "<"+urlRaw+">") {
			return
		}

		id := ParseIllustID(urlRaw)
		if id == "" {
			return
		}

		channel, ok := e.Channel()
		if !ok {
			return
		}
		nsfw := channel.NSFW()
		if thread, ok := channel.(discord.GuildThread); ok && thread.ParentID() != nil {
			gChannel, ok := e.Client().Caches.GuildMessageChannel(*thread.ParentID())
			if ok {
				nsfw = gChannel.NSFW()
			}
		}

		embed, file, components, buildErr := BuildPixivPost(id, nsfw, b)
		if buildErr != nil {
			sendErrorReply(b, fmt.Sprintf("%s\nRequester: %s", buildErr.Error(), e.Message.Author.ID.String()))
			return
		}

		msgCreate := discord.NewMessageCreate().
			WithEmbeds(embed).
			WithMessageReferenceByID(e.Message.ID).
			WithAllowedMentions(&discord.AllowedMentions{
				RepliedUser: false,
			})
		if file != nil {
			msgCreate = msgCreate.WithFiles(file)
		}
		if len(components) > 0 {
			msgCreate = msgCreate.WithComponents(components...)
		}

		_, _ = e.Client().Rest.CreateMessage(e.ChannelID, msgCreate)
	}
}

func sendErrorReply(b *dbot.Bot, message string) {
	id := snowflake.GetEnv("DEV_ERROR_CHANNEL_ID")
	if id == 0 {
		return
	}
	embed := discord.NewEmbed().
		WithTitle("Error").
		WithDescription(message).
		WithColor(0xff524f)

	_, _ = b.Client.Rest.CreateMessage(id, discord.NewMessageCreate().WithEmbeds(embed))
}

func ParseUserID(input string) string {
	if match := userPattern.FindStringSubmatch(input); len(match) > 1 {
		return match[1]
	}
	if match := memberPattern.FindStringSubmatch(input); len(match) > 1 {
		return match[1]
	}
	input = strings.TrimSpace(input)
	if numericPattern.MatchString(input) {
		return input
	}
	return ""
}

func pixivUserComponents(userID string, index int, totalIllusts int, currentIllustID int64, pageCount int) []discord.LayoutComponent {
	prevIdx := strconv.Itoa(index - 1)
	nextIdx := strconv.Itoa(index + 1)

	indicatorText := fmt.Sprintf("Illust %d/%d", index+1, totalIllusts)
	if index == 0 {
		indicatorText = fmt.Sprintf("Illust %d/%d (Latest)", index+1, totalIllusts)
	}

	btnPrev := discord.NewDangerButton("◀ Prev", fmt.Sprintf("/pixiv/user/%s/idx/%s", userID, prevIdx)).
		WithDisabled(index <= 0)
	btnIndicator := discord.NewSecondaryButton(indicatorText, "user-indicator").
		WithDisabled(true)
	btnNext := discord.NewSuccessButton("Next ▶", fmt.Sprintf("/pixiv/user/%s/idx/%s", userID, nextIdx)).
		WithDisabled(index >= totalIllusts-1)

	btnRandom := discord.NewSecondaryButton("🎲 Random", fmt.Sprintf("/pixiv/user/%s/idx/random", userID))

	row1Btns := []discord.InteractiveComponent{btnPrev, btnIndicator, btnNext}
	if pageCount > 1 {
		btnViewPages := discord.NewPrimaryButton(fmt.Sprintf("🖼️ View All %d Images", pageCount), fmt.Sprintf("/pixiv/user/%s/viewillust/%d", userID, currentIllustID))
		row1Btns = append(row1Btns, btnViewPages)
	}
	row1Btns = append(row1Btns, btnRandom)

	row1 := discord.NewActionRow().AddComponents(row1Btns...)
	return []discord.LayoutComponent{row1}
}

func visibleArtworks(illusts []utils.HibiApiIllustResponse, allowAdult bool) []*utils.HibiApiIllustResponse {
	filtered := make([]*utils.HibiApiIllustResponse, 0, len(illusts))
	for i := range illusts {
		if allowAdult || (illusts[i].SanityLevel < 5 && illusts[i].XRestrict == 0) {
			filtered = append(filtered, &illusts[i])
		}
	}
	return filtered
}

func navigationIndex(value string) int {
	if value == "random" {
		return -1
	}
	index, _ := strconv.Atoi(value)
	return max(index, 0)
}

func selectIndex(index, count int) int {
	if index == -1 {
		return rand.Intn(count)
	}
	return min(max(index, 0), count-1)
}

func BuildPixivUserPost(userID string, index int, isNSFWChannel bool, b *dbot.Bot) (discord.Embed, []discord.LayoutComponent, error) {
	var userResp *utils.HibiApiUserResponse
	var userErr error
	var profile sync.WaitGroup
	profile.Add(1)
	go func() {
		defer profile.Done()
		userResp, userErr = utils.RequestHibiApiUser(userID)
	}()
	illusts, err := utils.RequestHibiApiUserIllusts(userID)
	profile.Wait()
	if userErr != nil || userResp == nil {
		return discord.Embed{}, nil, fmt.Errorf("Could not contact the API for Pixiv User ID: %s", userID)
	}
	if err != nil {
		return discord.Embed{}, nil, fmt.Errorf("Could not fetch illustrations for Pixiv User ID: %s", userID)
	}

	filtered := visibleArtworks(illusts, isNSFWChannel)
	if len(filtered) == 0 {
		if !isNSFWChannel {
			return discord.Embed{}, nil, fmt.Errorf("All recent artworks by this artist are NSFW. Please run this command in a NSFW channel to view them.")
		}
		return discord.Embed{}, nil, fmt.Errorf("This artist has no illustrations.")
	}

	index = selectIndex(index, len(filtered))
	currentIllust := filtered[index]
	illust, ok := utils.ParseHibiApiIllust(currentIllust)
	if !ok || len(illust.Urls) == 0 {
		return discord.Embed{}, nil, fmt.Errorf("Could not parse illustration data for ID: %d", currentIllust.ID)
	}

	bio := userResp.User.Comment
	if bio == "" {
		bio = "No bio provided."
	}
	cleanedBio := utils.ConvertMarkdown(bio)

	pubDate := currentIllust.CreateDate
	if len(pubDate) >= 10 {
		pubDate = pubDate[:10]
	}

	embed := discord.NewEmbed().
		WithAuthorName("\u200b").
		WithAuthorURL(fmt.Sprintf("https://www.pixiv.net/users/%d", userResp.User.ID)).
		WithAuthorIcon(utils.ConvertPixivImage(userResp.User.ProfileImageUrls.Medium)).
		WithTitle(fmt.Sprintf("%s (@%s)", userResp.User.Name, userResp.User.Account)).
		WithURL(fmt.Sprintf("https://www.pixiv.net/users/%d", userResp.User.ID)).
		WithDescription(cleanedBio).
		WithColor(0x0096fa).
		AddField("🎨Illustrations", strconv.Itoa(userResp.Profile.TotalIllusts), true).
		AddField("📚Manga", strconv.Itoa(userResp.Profile.TotalManga), true).
		AddField("👥Following", strconv.Itoa(userResp.Profile.TotalFollowUsers), true).
		AddField("Current Illustration", fmt.Sprintf("[%s](https://www.pixiv.net/artworks/%d)", currentIllust.Title, currentIllust.ID), false).
		WithImage(illust.Urls[0]).
		WithFooterText(fmt.Sprintf("👀 %s • 🔖 %s • Published %s", strconv.Itoa(currentIllust.TotalView), strconv.Itoa(currentIllust.TotalBookmarks), pubDate))

	components := pixivUserComponents(userID, index, len(filtered), currentIllust.ID, len(illust.Urls))
	return embed, components, nil
}

func PixivUserButtonHandler(e *handler.ComponentEvent, b *dbot.Bot) error {
	userID := e.Vars["userId"]
	idxStr := e.Vars["index"]

	nsfw := false
	if channel, ok := e.Channel().MessageChannel.(discord.GuildMessageChannel); ok {
		nsfw = channel.NSFW()
	}

	index := navigationIndex(idxStr)

	embed, components, err := BuildPixivUserPost(userID, index, nsfw, b)
	if err != nil {
		return err
	}

	return e.UpdateMessage(pixivUpdate(embed, components))
}

func PixivUserViewIllustButtonHandler(e *handler.ComponentEvent, b *dbot.Bot) error {
	illustID := e.Vars["illustId"]

	nsfw := false
	if channel, ok := e.Channel().MessageChannel.(discord.GuildMessageChannel); ok {
		nsfw = channel.NSFW()
	}

	embed, file, components, buildErr := BuildPixivPost(illustID, nsfw, b)
	if buildErr != nil {
		return e.CreateMessage(discord.NewMessageCreate().
			WithContent(buildErr.Error()).
			WithEphemeral(true))
	}

	msgCreate := discord.NewMessageCreate().
		WithEmbeds(embed)
	if file != nil {
		msgCreate = msgCreate.WithFiles(file)
	}
	if len(components) > 0 {
		msgCreate = msgCreate.WithComponents(components...)
	}

	return e.CreateMessage(msgCreate)
}

func pixivRankingComponents(mode, date string, index int, totalIllusts int, currentIllustID int64, pageCount int) []discord.LayoutComponent {
	safeMode := mode
	if safeMode == "" {
		safeMode = "default"
	}
	safeDate := date
	if safeDate == "" {
		safeDate = "latest"
	}

	prevIdx := strconv.Itoa(index - 1)
	nextIdx := strconv.Itoa(index + 1)

	indicatorText := fmt.Sprintf("Rank %d/%d", index+1, totalIllusts)
	if index == 0 {
		indicatorText = fmt.Sprintf("Rank %d/%d (Top)", index+1, totalIllusts)
	}

	btnPrev := discord.NewDangerButton("◀ Prev", fmt.Sprintf("/pixiv/ranking/%s/%s/idx/%s", safeMode, safeDate, prevIdx)).
		WithDisabled(index <= 0)
	btnIndicator := discord.NewSecondaryButton(indicatorText, "ranking-indicator").
		WithDisabled(true)
	btnNext := discord.NewSuccessButton("Next ▶", fmt.Sprintf("/pixiv/ranking/%s/%s/idx/%s", safeMode, safeDate, nextIdx)).
		WithDisabled(index >= totalIllusts-1)

	btnRandom := discord.NewSecondaryButton("🎲 Random", fmt.Sprintf("/pixiv/ranking/%s/%s/idx/random", safeMode, safeDate))

	row1Btns := []discord.InteractiveComponent{btnPrev, btnIndicator, btnNext}
	if pageCount > 1 {
		btnViewPages := discord.NewPrimaryButton(fmt.Sprintf("🖼️ View All %d Images", pageCount), fmt.Sprintf("/pixiv/user/ranking/viewillust/%d", currentIllustID))
		row1Btns = append(row1Btns, btnViewPages)
	}
	row1Btns = append(row1Btns, btnRandom)

	row1 := discord.NewActionRow().AddComponents(row1Btns...)
	return []discord.LayoutComponent{row1}
}

func BuildPixivRankingPost(mode, date string, index int, isNSFWChannel bool, b *dbot.Bot) (discord.Embed, []discord.LayoutComponent, error) {
	illusts, err := utils.RequestHibiApiRanking(mode, date)
	if err != nil || len(illusts) == 0 {
		return discord.Embed{}, nil, fmt.Errorf("Could not fetch Pixiv ranking data.")
	}

	filtered := visibleArtworks(illusts, isNSFWChannel)
	if len(filtered) == 0 {
		if !isNSFWChannel {
			return discord.Embed{}, nil, fmt.Errorf("All illustrations in this ranking are NSFW. Please run this command in a NSFW channel to view them.")
		}
		return discord.Embed{}, nil, fmt.Errorf("No illustrations found for this ranking.")
	}

	index = selectIndex(index, len(filtered))
	currentIllust := filtered[index]
	illust, ok := utils.ParseHibiApiIllust(currentIllust)
	if !ok || len(illust.Urls) == 0 {
		return discord.Embed{}, nil, fmt.Errorf("Could not parse illustration data for ID: %d", currentIllust.ID)
	}

	pubDate := currentIllust.CreateDate
	if len(pubDate) >= 10 {
		pubDate = pubDate[:10]
	}

	displayMode := mode
	if displayMode == "" {
		displayMode = "daily"
	}

	rankVal := fmt.Sprintf("%d/%d", index+1, len(filtered))
	if index == 0 {
		rankVal = fmt.Sprintf("🥇 %d/%d (Top)", index+1, len(filtered))
	} else if index == 1 {
		rankVal = fmt.Sprintf("🥈 %d/%d", index+1, len(filtered))
	} else if index == 2 {
		rankVal = fmt.Sprintf("🥉 %d/%d", index+1, len(filtered))
	}

	embed := discord.NewEmbed().
		WithAuthorName(fmt.Sprintf("%s (@%s)", currentIllust.User.Name, currentIllust.User.Account)).
		WithAuthorURL(fmt.Sprintf("https://www.pixiv.net/users/%d", currentIllust.User.ID)).
		WithAuthorIcon(utils.ConvertPixivImage(currentIllust.User.ProfileImageUrls.Medium)).
		WithTitle(currentIllust.Title).
		WithURL(fmt.Sprintf("https://www.pixiv.net/artworks/%d", currentIllust.ID)).
		WithDescription(illust.Caption).
		WithColor(0x0096fa).
		AddField("Rank", rankVal, true).
		AddField("Ranking Mode", strings.Title(strings.ReplaceAll(displayMode, "_", " ")), true).
		WithImage(illust.Urls[0]).
		WithFooterText(fmt.Sprintf("👀 %s • 🔖 %s • Published %s", strconv.Itoa(currentIllust.TotalView), strconv.Itoa(currentIllust.TotalBookmarks), pubDate))

	components := pixivRankingComponents(mode, date, index, len(filtered), currentIllust.ID, len(illust.Urls))
	return embed, components, nil
}

func PixivRankingButtonHandler(e *handler.ComponentEvent, b *dbot.Bot) error {
	mode := e.Vars["mode"]
	date := e.Vars["date"]
	idxStr := e.Vars["index"]

	if mode == "default" {
		mode = ""
	}
	if date == "latest" {
		date = ""
	}

	nsfw := false
	if channel, ok := e.Channel().MessageChannel.(discord.GuildMessageChannel); ok {
		nsfw = channel.NSFW()
	}

	index := navigationIndex(idxStr)

	embed, components, err := BuildPixivRankingPost(mode, date, index, nsfw, b)
	if err != nil {
		return err
	}

	return e.UpdateMessage(pixivUpdate(embed, components))
}

func pixivSearchComponents(query, typeOpt, sortOpt string, nsfwOpt bool, index int, totalIllusts int, currentIllustID int64, pageCount int) []discord.LayoutComponent {
	safeQuery := query
	if safeQuery == "" {
		safeQuery = "default"
	}
	safeQueryEsc := url.QueryEscape(safeQuery)

	safeType := typeOpt
	if safeType == "" {
		safeType = "tag"
	}
	safeSort := sortOpt
	if safeSort == "" {
		safeSort = "date_desc"
	}
	nsfwStr := "false"
	if nsfwOpt {
		nsfwStr = "true"
	}

	prevIdx := strconv.Itoa(index - 1)
	nextIdx := strconv.Itoa(index + 1)

	indicatorText := fmt.Sprintf("Result %d/%d", index+1, totalIllusts)

	btnPrev := discord.NewDangerButton("◀ Prev", fmt.Sprintf("/pixiv/search/%s/%s/%s/%s/idx/%s", safeQueryEsc, safeType, safeSort, nsfwStr, prevIdx)).
		WithDisabled(index <= 0)
	btnIndicator := discord.NewSecondaryButton(indicatorText, "search-indicator").
		WithDisabled(true)
	btnNext := discord.NewSuccessButton("Next ▶", fmt.Sprintf("/pixiv/search/%s/%s/%s/%s/idx/%s", safeQueryEsc, safeType, safeSort, nsfwStr, nextIdx)).
		WithDisabled(index >= totalIllusts-1)

	btnRandom := discord.NewSecondaryButton("🎲 Random", fmt.Sprintf("/pixiv/search/%s/%s/%s/%s/idx/random", safeQueryEsc, safeType, safeSort, nsfwStr))

	row1Btns := []discord.InteractiveComponent{btnPrev, btnIndicator, btnNext}
	if pageCount > 1 {
		btnViewPages := discord.NewPrimaryButton(fmt.Sprintf("🖼️ View All %d Images", pageCount), fmt.Sprintf("/pixiv/user/search/viewillust/%d", currentIllustID))
		row1Btns = append(row1Btns, btnViewPages)
	}
	row1Btns = append(row1Btns, btnRandom)

	row1 := discord.NewActionRow().AddComponents(row1Btns...)
	return []discord.LayoutComponent{row1}
}

func BuildPixivSearchPost(query, typeOpt, sortOpt string, index int, nsfwOpt bool, isNSFWChannel bool, b *dbot.Bot) (discord.Embed, []discord.LayoutComponent, error) {
	target := "partial_match_for_tags"
	typeLabel := "Tag (Partial)"
	switch typeOpt {
	case "exact_tag":
		target = "exact_match_for_tags"
		typeLabel = "Exact Tag"
	case "title_and_caption":
		target = "title_and_caption"
		typeLabel = "Title & Caption"
	}

	sort := sortOpt
	if sort == "" {
		sort = "date_desc"
	}

	illusts, err := utils.RequestHibiApiSearch(query, target, sort)
	if err != nil || len(illusts) == 0 {
		return discord.Embed{}, nil, fmt.Errorf("No illustrations found for search query: %s", query)
	}

	filtered := visibleArtworks(illusts, isNSFWChannel && nsfwOpt)
	if len(filtered) == 0 {
		if !isNSFWChannel {
			return discord.Embed{}, nil, fmt.Errorf("All search results for '%s' are NSFW. Please run this command in a NSFW channel to view them.", query)
		}
		return discord.Embed{}, nil, fmt.Errorf("No illustrations found for search query: %s", query)
	}

	index = selectIndex(index, len(filtered))
	currentIllust := filtered[index]
	illust, ok := utils.ParseHibiApiIllust(currentIllust)
	if !ok || len(illust.Urls) == 0 {
		return discord.Embed{}, nil, fmt.Errorf("Could not parse illustration data for ID: %d", currentIllust.ID)
	}

	pubDate := currentIllust.CreateDate
	if len(pubDate) >= 10 {
		pubDate = pubDate[:10]
	}

	embed := discord.NewEmbed().
		WithAuthorName(fmt.Sprintf("%s (@%s)", currentIllust.User.Name, currentIllust.User.Account)).
		WithAuthorURL(fmt.Sprintf("https://www.pixiv.net/users/%d", currentIllust.User.ID)).
		WithAuthorIcon(utils.ConvertPixivImage(currentIllust.User.ProfileImageUrls.Medium)).
		WithTitle(query).
		WithURL(fmt.Sprintf("https://www.pixiv.net/tags/%s/artworks", url.QueryEscape(query))).
		WithDescription(illust.Caption).
		WithColor(0x0096fa).
		AddField("Search Query", query, true).
		AddField("Search Type", typeLabel, true).
		AddField("Current Illustration", fmt.Sprintf("[%s](https://www.pixiv.net/artworks/%d)", currentIllust.Title, currentIllust.ID), false).
		WithImage(illust.Urls[0]).
		WithFooterText(fmt.Sprintf("👀 %s • 🔖 %s • Published %s", strconv.Itoa(currentIllust.TotalView), strconv.Itoa(currentIllust.TotalBookmarks), pubDate))

	components := pixivSearchComponents(query, typeOpt, sortOpt, nsfwOpt, index, len(filtered), currentIllust.ID, len(illust.Urls))
	return embed, components, nil
}

func PixivSearchButtonHandler(e *handler.ComponentEvent, b *dbot.Bot) error {
	queryEsc := e.Vars["query"]
	query, _ := url.QueryUnescape(queryEsc)
	typeOpt := e.Vars["type"]
	sortOpt := e.Vars["sort"]
	nsfwStr := e.Vars["nsfw"]
	idxStr := e.Vars["index"]

	if query == "default" {
		query = ""
	}
	if typeOpt == "tag" {
		typeOpt = ""
	}
	if sortOpt == "date_desc" {
		sortOpt = ""
	}
	nsfwOpt := nsfwStr == "true"

	nsfw := false
	if channel, ok := e.Channel().MessageChannel.(discord.GuildMessageChannel); ok {
		nsfw = channel.NSFW()
	}

	index := navigationIndex(idxStr)

	embed, components, err := BuildPixivSearchPost(query, typeOpt, sortOpt, index, nsfwOpt, nsfw, b)
	if err != nil {
		return err
	}

	return e.UpdateMessage(pixivUpdate(embed, components))
}
