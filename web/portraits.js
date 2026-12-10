// Draw in VIC-II color numbers. A hand-picked Spectrum translation keeps
// the details distinct even where there is no brown, grey or skin tone.
const spectrum = [0,14,2,12,3,4,1,13,6,2,10,1,5,11,8,7];
export const subjects = ['Face','Alien','Cat','Dog','Butterfly'];

export function portrait(subject, palette) {
  const pick = (...options) => options[Math.floor(Math.random()*options.length)];
  const art = new Array(256);
  // Light silhouettes want a dark field. Keep the outlines, ears and
  // antennas visible on both machines, including Spectrum substitutions.
  const dot = (x,y,color) => {art[16*y+x] = color;};
  function pair(x,y,color) {
    dot(x,y,color);
    dot(15-x,y,color);
  }
  // Each number is the left edge of one row of a symmetrical silhouette.
  function shape(y,edges,color) {
    for (const edge of edges) {
      for (let x=edge; x<8; x++) pair(x,y,color);
      y++;
    }
  }
  function eyes(y,spacing) {
    for (let x=spacing; x<spacing+2; x++) {
      pair(x,y,0);
      pair(x,y+1,0);
    }
    pair(spacing,y,1);
  }
  function smile(y) {
    pair(6,y,0);
    pair(7,y+1,0);
  }

  if (subject==='Face') {
    art.fill(pick(3,7,13,15,5));
    const hair=pick(0,9,2,6,11,4), skin=pick(7,10,15,8,1);
    const long=pick(true,false), part=pick(0,1,2);
    shape(12,[5,3,2,1],pick(6,4,5,2));
    shape(1,[6,4,3,2,2,2,2,2,3,3,4],hair);
    if (long) for (let y=8;y<14;y++) {pair(2,y,hair); pair(3,y,hair);}
    shape(4,[5,4,3,3,2,3,4,5,6],skin);
    for (let x=4;x<12;x++) {
      const bang=part===0 ? pick(4,5,6) : part===1 ? (x<7 ? 6 : 4) : Math.floor(7-Math.abs(x-8)*.8);
      for (let y=3;y<=bang;y++) dot(x,y,hair);
    }
    for (let x=5;x<8;x++) dot(x,2,12);
    if (pick(true,false,false)) {
      for (let x=3;x<=7;x++) pair(x,7,0);
      for (let x=4;x<=6;x++) pair(x,8,0);
      pair(4,8,1);
    } else {
      eyes(7,5);
    }
    pair(4,9,skin===10 ? 2 : 10);
    if (pick(true,false)) smile(10);
    else pair(7,11,0);
    pair(7,13,skin);
  } else if (subject==='Alien') {
    art.fill(pick(6,2,11,9));
    const [base,shade]=pick([13,5],[3,6],[7,8],[1,14],[10,4]);
    const round=pick(true,false);
    shape(2,round ? [6,4,3,2,1,1,1,2,3,4,5,6] : [5,3,3,2,2,2,2,3,4,4,5,6],shade);
    shape(2,round ? [6,4,3,2,1,1,1,2,3,4,5] : [5,3,3,2,2,2,2,3,4,4,5],base);
    if (pick(true,false)) {
      pair(4,3,base);pair(3,2,base);pair(3,1,shade);
    }
    const offset=pick(0,1);
    for (const [i,row] of ['00','000','000',' 00'].entries()) {
      for (let j=0;j<row.length;j++) if (row[j]==='0') pair(3+offset+j,i+6,0);
    }
    pair(4+offset,7,1);
    if (pick(true,false)) pair(6,5,shade);
    pair(7,11,0);
    if (pick(true,false)) pair(6,10,0);
  } else if (subject==='Butterfly') {
    art.fill(pick(7,3,13,15));
    const [wing,spot]=pick([8,7],[14,3],[4,10],[5,13],[10,7],[6,1]);
    const edges=pick([3,1,1,0,1,2,4,2,2,2,3,4],[2,1,1,1,2,3,4,2,1,2,3,5]);
    for (let row=0; row<edges.length; row++) {
      const inner=[3,5,6,6,6,6,6,6,6,6,5,5][row];
      for (let x=edges[row];x<=inner;x++) {
        pair(x,row+2,x===edges[row] || x===inner || row===11 ? 0 : wing);
      }
    }
    for (const y of [5,11]) {
      const x=pick(3,4);
      pair(x,y,spot);pair(x+1,y,spot);pair(x,y+1,spot);pair(x,y-1,1);
    }
    for (let y=5;y<12;y++) pair(7,y,0);
    pair(6,4,0);pair(5,3,0);pair(7,6,spot);
  } else {
    const cat=subject==='Cat';
    const [fur,shade]=pick([8,9],[7,8],[15,11],[1,12],[10,2],[3,6]);
    art.fill(pick(4,6,5,14));
    const patch=pick(true,false);
    if (cat) {
      for (let y=2;y<7;y++) {
        for (let x=2;x<=y;x++) pair(x,y,x===2 || x===y ? shade : 10);
      }
    } else {
      const ear=pick(9,11,2,0);
      for (let y=4;y<12;y++) {
        for (let x=(y===4 || y===11 ? 2 : 1);x<5;x++) pair(x,y,ear);
      }
    }
    shape(4,[5,3,3,2,2,2,2,3,4,6],shade);
    shape(4,[5,3,3,2,2,2,2,3,4],fur);
    if (cat) {
      for (let x=5;x<=7;x+=2) {
        const end=pick(5,6);
        for (let y=4;y<=end;y++) pair(x,y,shade);
      }
      for (const y of [9,11]) {pair(1,y,0);pair(2,y,0);pair(3,y,0);}
    } else if (patch) {
      for (let y=5;y<10;y++) for (let x=3;x<7;x++) dot(x,y,shade);
    }
    eyes(7,pick(4,5));
    shape(9,[7,5,5,6],1);
    pair(7,9,0);
    if (cat) {
      pair(6,11,0);pair(7,10,0);
    } else {
      pair(7,10,0);pair(7,12,10);pair(7,13,10);
    }
  }
  return palette==='c' ? art : art.map(i=>spectrum[i]);
}
