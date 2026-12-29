const rightContent = document.querySelector('.grid__right-content');
if (rightContent) {
  const grid = rightContent.closest('.grid');
  [...rightContent.children].forEach((el) => grid.appendChild(el));
  rightContent.remove();
}

const grids = document.querySelectorAll('.grid');
if (grids.length >= 2) {
  const first = grids[1];
  const second = grids[2];
  first.id = 'grid-common';
  second.querySelectorAll('.card__wrapper').forEach((card) => first.appendChild(card));
  second.remove();
}

function placeCard(cardId, gridId, position) {
  const grid = document.getElementById(gridId);
  const card = document.getElementById(cardId);
  if (!grid || !card) return;

  const cards = [...grid.querySelectorAll('.card__wrapper')];
  card.remove();

  const target = cards.filter((c) => c !== card)[position];
  target ? grid.insertBefore(card, target) : grid.appendChild(card);
}

function placeGrid(gridId, position) {
  const wrapper = document.querySelector('.wrapper');
  const grid = document.getElementById(gridId);
  if (!wrapper || !grid) return;

  const grids = [...wrapper.querySelectorAll('.grid')];
  grid.remove();

  const target = grids.filter((g) => g !== grid)[position];
  target ? wrapper.insertBefore(grid, target) : wrapper.appendChild(grid);
}

placeCard('card-Grafika%2C%20Zhivopis', 'grid-common', 3);
placeCard('card-Code', 'grid-common', 4);
placeCard('card-Digital%20art', 'grid-common', 5);
placeCard('card-Fotografiia', 'grid-common', 6);
placeCard('card-About', 'grid-common', 7);

// Ad marquee — 3rd grid
const marqueeStyle = document.createElement('style');
document.head.appendChild(marqueeStyle);

const marqueeGrid = document.createElement('div');
marqueeGrid.id = 'grid-marquee';
marqueeGrid.className = 'grid';

const marqueeCard = document.createElement('a');
marqueeCard.className = 'card__wrapper border_light';
marqueeCard.href = 'https://t.me/iwwwanow';
marqueeCard.target = '_blank';
marqueeCard.rel = 'noopener';
marqueeCard.style.cssText = 'grid-column: 1 / -1; overflow: hidden; text-decoration: none; background: #ff0000; height: 80px;';

const marqueeUnit = 'РЕКЛАМНОЕ МЕСТО СДАЕТСЯ — 1000 РУБ/МЕС\u2003\u2003ПО ВСЕМ ВОПРОСАМ — TELEGRAM @iwwwanow\u2003\u2003';
const marqueeText = marqueeUnit.repeat(3) + '\u2003'.repeat(40) + marqueeUnit.repeat(3) + '\u2003'.repeat(40);
const inner = document.createElement('div');
inner.style.cssText = 'display:flex; align-items:center; height:100%; white-space:nowrap; will-change:transform; font-size:1.4rem; line-height:1;';
inner.innerHTML = `<h2 style="margin:0; color:#fff; flex-shrink:0;">${marqueeText + marqueeText}</h2>`;
const marqueeHr = document.createElement('fieldset');
marqueeHr.className = 'hr_fieldset';
marqueeHr.innerHTML = '<legend><h6>ad</h6></legend>';

marqueeCard.appendChild(inner);
marqueeGrid.appendChild(marqueeHr);
marqueeGrid.appendChild(marqueeCard);

const wrapper = document.querySelector('.wrapper');
const allGrids = [...wrapper.querySelectorAll('.grid')];
wrapper.insertBefore(marqueeGrid, allGrids[2]);

requestAnimationFrame(() => {
  const pxPerSec = 200;
  const halfWidth = inner.scrollWidth / 2;
  const duration = halfWidth / pxPerSec;
  marqueeStyle.textContent = `@keyframes marquee { from { transform: translateX(0); } to { transform: translateX(-${halfWidth}px); } }`;
  inner.style.animation = `marquee ${duration.toFixed(2)}s linear infinite`;
});

placeGrid('grid-featured-projects', 3);
placeCard('card-_featured-projects-Put%20k%20khramu%20Bogini%20Tsvetov', 'grid-featured-projects', 0);
placeCard('card-_featured-projects-owo', 'grid-featured-projects', 1);
placeCard('card-_featured-projects-xtc-toaster', 'grid-featured-projects', 2);
placeCard('card-_featured-projects-Vstrecha%20s%20Boginei%20Tsvetov%201', 'grid-featured-projects', 3);
placeCard('card-_featured-projects-frames', 'grid-featured-projects', 4);

placeGrid('grid-artworks-for-sale', 4);
placeCard('card-_artworks-for-sale-Shaman', 'grid-artworks-for-sale', 0);
placeCard('card-_artworks-for-sale-Faust', 'grid-artworks-for-sale', 1);
placeCard('card-_artworks-for-sale-Shaman%202', 'grid-artworks-for-sale', 2);
placeCard('card-_artworks-for-sale-Put%20k%20khramu%20Bogini%20Tsvetov', 'grid-artworks-for-sale', 3);
