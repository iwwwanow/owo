// OWO
import {makeFramesHover} from './frames.js?static'

const loader = document.createElement('div');
loader.style.cssText = 'position:fixed;inset:0;background:#e0e0e0;z-index:9999;';
document.body.appendChild(loader);

import('./layout.js?static')
  .then(() => import('./cards.js?static'))
  .then((cards) => cards.ready)
  .then(() => loader.remove());

makeFramesHover('#grid-artworks-for-sale')
