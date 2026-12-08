import type { Component } from 'vue';
import {
  PhArticle,
  PhChatsCircle,
  PhHeadphones,
  PhImage,
  PhSquaresFour,
  PhVideo,
} from '@phosphor-icons/vue';
import type { ViewSelection } from '@/utils/feedView';

export const viewIcons: Record<ViewSelection, Component> = {
  all: PhSquaresFour,
  articles: PhArticle,
  social: PhChatsCircle,
  pictures: PhImage,
  videos: PhVideo,
  audio: PhHeadphones,
};
