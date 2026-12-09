import { computed, type Component } from 'vue';
import { useI18n } from 'vue-i18n';
import {
  PhArrowClockwise,
  PhArrowDown,
  PhArrowSquareOut,
  PhArrowUp,
  PhArticle,
  PhCheckCircle,
  PhCircle,
  PhClockCountdown,
  PhFolderSimple,
  PhFunnel,
  PhGear,
  PhKeyboard,
  PhMagnifyingGlass,
  PhMonitor,
  PhMoon,
  PhPause,
  PhPlay,
  PhPlus,
  PhRssSimple,
  PhSidebar,
  PhSparkle,
  PhStar,
  PhSun,
  PhX,
} from '@phosphor-icons/vue';
import { useAppStore } from '@/stores/app';
import { usePlayerStore } from '@/stores/player';
import { useSmartLists } from '@/composables/ui/useSmartLists';
import { shortcutSearchLabels } from '@/config/settingsSearch';
import type { KeyboardShortcuts } from '@/composables/ui/shortcutBindings';
import { VIEW_SELECTIONS, type ViewSelection } from '@/utils/feedView';
import { viewIcons } from '@/components/sidebar/viewIcons';

export type CommandGroup =
  'views' | 'navigation' | 'actions' | 'article' | 'player' | 'feeds' | 'categories';

export interface PaletteCommand {
  /** Stable id, used to remember recent commands. */
  id: string;
  title: string;
  group: CommandGroup;
  icon: Component;
  keywords?: string[];
  /** The keyboard shortcut that does the same, shown as a hint. */
  shortcut?: keyof KeyboardShortcuts;
  run: () => void;
}

/** Runs a keyboard-shortcut action through the shared shortcut handler. */
export function runShortcutAction(action: keyof KeyboardShortcuts): void {
  window.dispatchEvent(new CustomEvent('run-shortcut-action', { detail: { action } }));
}

function feedCategoryMatches(feedCategory: string, category: string): boolean {
  if (category === '') return feedCategory === '';
  return feedCategory === category || feedCategory.startsWith(`${category}/`);
}

/** Every command the palette offers, built from the current app state. */
export function usePaletteCommands() {
  const { t } = useI18n();
  const store = useAppStore();
  const player = usePlayerStore();
  const smartLists = useSmartLists();

  const action = (
    name: keyof KeyboardShortcuts,
    group: CommandGroup,
    icon: Component,
    keywords: string[] = []
  ): PaletteCommand => ({
    id: `action:${name}`,
    title: t(shortcutSearchLabels[name as keyof typeof shortcutSearchLabels] ?? name),
    group,
    icon,
    keywords,
    shortcut: name,
    run: () => runShortcutAction(name),
  });

  /** Leaves the image gallery and any view the target is not part of. */
  function showInTimeline(feedIds: number[]) {
    if (store.currentFilter === 'imageGallery') void store.setFilter('all');
    const views = new Set(feedIds.map((id) => store.feedViews.get(id)));
    if (store.currentView !== 'all' && !views.has(store.currentView)) {
      const only = views.size === 1 ? ([...views][0] as ViewSelection | undefined) : undefined;
      store.setView(only ?? 'all');
    }
  }

  /** Shows the article list where the Pictures gallery replaces it. */
  function leaveGallery() {
    if (store.currentFilter === 'imageGallery') void store.setFilter('all');
    if (store.isPicturesGallery) store.setView('all');
  }

  const baseCommands = computed<PaletteCommand[]>(() => {
    const commands: PaletteCommand[] = [];

    for (const view of VIEW_SELECTIONS) {
      const name = t(`sidebar.view.${view}`);
      commands.push({
        id: `view:${view}`,
        title: t('commandPalette.goToView', { view: name }),
        group: 'views',
        icon: viewIcons[view],
        keywords: [view, name],
        run: () => store.setView(view),
      });
    }

    for (const item of smartLists.items.value) {
      commands.push({
        id: `list:${item.id}`,
        title: item.label,
        group: 'navigation',
        icon: item.icon,
        keywords: [item.id],
        shortcut: item.shortcut?.[0],
        run: () => smartLists.select(item.id),
      });
    }

    commands.push(
      action('refreshFeeds', 'actions', PhArrowClockwise, ['update', 'sync', '刷新']),
      action('markAllRead', 'actions', PhCheckCircle, ['read', '已读']),
      action('addFeed', 'actions', PhPlus, ['subscribe', 'rss', '订阅']),
      action('focusSearch', 'actions', PhMagnifyingGlass, ['find', '搜索']),
      action('toggleFilter', 'actions', PhFunnel, ['filter', '筛选']),
      action('toggleFeedList', 'actions', PhSidebar, ['sidebar', '侧栏']),
      {
        id: 'ai:reading-report',
        title: t('article.report.paletteCommand'),
        group: 'actions',
        icon: PhSparkle,
        keywords: ['ai', 'report', 'summary', 'brief', 'digest', '报告', '总结', '简报', '摘要'],
        run: () => {
          // The report reads the article list, which the Pictures gallery replaces.
          leaveGallery();
          setTimeout(() => window.dispatchEvent(new CustomEvent('open-reading-report')), 0);
        },
      },
      action('openSettings', 'actions', PhGear, ['preferences', '设置']),
      {
        id: 'settings:shortcuts',
        title: t('commandPalette.editShortcuts'),
        group: 'actions',
        icon: PhKeyboard,
        keywords: ['keyboard', 'hotkey', '快捷键'],
        run: () =>
          window.dispatchEvent(new CustomEvent('show-settings', { detail: { tab: 'shortcuts' } })),
      },
      ...(
        [
          ['light', PhSun],
          ['dark', PhMoon],
          ['auto', PhMonitor],
        ] as const
      ).map(([theme, icon]): PaletteCommand => ({
        id: `theme:${theme}`,
        title: t('commandPalette.theme', { theme: t(`setting.general.${theme}`) }),
        group: 'actions',
        icon,
        keywords: ['theme', 'appearance', '主题', '外观'],
        run: () => store.setTheme(theme),
      }))
    );

    if (store.currentArticleId !== null) {
      commands.push(
        action('nextArticle', 'article', PhArrowDown),
        action('previousArticle', 'article', PhArrowUp),
        action('toggleReadStatus', 'article', PhCircle),
        action('toggleFavoriteStatus', 'article', PhStar),
        action('toggleReadLaterStatus', 'article', PhClockCountdown),
        action('openInBrowser', 'article', PhArrowSquareOut),
        action('toggleContentView', 'article', PhArticle)
      );
    }

    if (player.episode) {
      commands.push(
        {
          id: 'player:toggle',
          title: player.isPlaying ? t('article.podcast.pause') : t('article.podcast.resume'),
          group: 'player',
          icon: player.isPlaying ? PhPause : PhPlay,
          keywords: [player.episode.title, 'podcast', '播客'],
          run: () => void player.toggle(),
        },
        {
          id: 'player:close',
          title: t('article.podcast.closePlayer'),
          group: 'player',
          icon: PhX,
          keywords: ['podcast', 'stop', '播客'],
          run: () => player.stop(),
        }
      );
    }
    return commands;
  });

  // Feeds and categories are only offered for a typed query: there can be
  // thousands of them.
  const feedCommands = computed<PaletteCommand[]>(() => {
    const commands: PaletteCommand[] = store.feeds.map((feed) => ({
      id: `feed:${feed.id}`,
      title: feed.title || feed.url,
      group: 'feeds',
      icon: PhRssSimple,
      keywords: [feed.category || '', feed.url],
      run: () => {
        showInTimeline([feed.id]);
        store.setFeed(feed.id);
      },
    }));
    const categories = new Set<string>();
    for (const feed of store.feeds) {
      const parts = (feed.category || '').split('/').filter(Boolean);
      for (let i = 1; i <= parts.length; i++) categories.add(parts.slice(0, i).join('/'));
    }
    for (const category of categories) {
      commands.push({
        id: `category:${category}`,
        title: category,
        group: 'categories',
        icon: PhFolderSimple,
        run: () => {
          showInTimeline(
            store.feeds
              .filter((feed) => feedCategoryMatches(feed.category || '', category))
              .map((feed) => feed.id)
          );
          store.setCategory(category);
        },
      });
    }
    return commands;
  });

  /** Searches saved articles for the text, in the article list's search bar. */
  function searchArticles(query: string): PaletteCommand {
    return {
      id: 'search:articles',
      title: t('commandPalette.searchArticles', { query }),
      group: 'actions',
      icon: PhMagnifyingGlass,
      run: () => {
        // Search lives in the article list, which the Pictures gallery replaces.
        leaveGallery();
        // Let the list mount before handing it the query.
        setTimeout(
          () => window.dispatchEvent(new CustomEvent('search-articles', { detail: { query } })),
          0
        );
      },
    };
  }

  return { baseCommands, feedCommands, searchArticles };
}
