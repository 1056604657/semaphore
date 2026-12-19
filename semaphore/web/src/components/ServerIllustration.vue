<template>
  <svg width="216" height="124" viewBox="0 0 216 124" fill="none" aria-hidden="true">
    <defs>
      <linearGradient id="rack-side" x1="0" y1="0" x2="0.8" y2="1">
        <stop stop-color="#7ea6ff" /><stop offset="1" stop-color="#315eea" />
      </linearGradient>
      <linearGradient id="rack-top" x2=".9" y2="1">
        <stop stop-color="#fafdff" /><stop offset="1" stop-color="#c8d9ff" />
      </linearGradient>
    </defs>
    <g stroke="#99b4f5" stroke-linejoin="round">
      <path opacity=".4" d="M15 83 108 31l93 52-93 37z" stroke-dasharray="3 5"/>
      <path d="M29 54v11l43 22m116-38v18l-47 20M108 98v14" stroke-width="1.5"/>
      <path fill="#eff5ff" d="M22 52l7-4 7 4-7 4zM181 49l7-4 7 4-7 4zM101 113l7-4 7 4-7 4z" />
      <path opacity=".4" fill="#81a4ff" stroke="none" d="M55 84l53-25 53 25-53 24z"/>
    </g>
    <g v-for="i in [2,1,0]" :key="i" :transform="'translate(0 ' + (i * 21) + ')'">
      <path fill="#e4efff" stroke="#83a9f6"
        d="M64 24l44 18 44-18v15q0 2-3 3l-39 16q-2 1-4 0L67 42q-3-1-3-3z"/>
      <path fill="url(#rack-side)" d="M108 42l44-18v15q0 2-3 3l-39 16-2 .5z"/>
      <path fill="url(#rack-top)" stroke="#93b3fa"
        d="M66 22l39-16q3-1 6 0l39 16q4 2 0 4l-39 16q-3 1-6 0L66 26q-4-2 0-4z"/>
      <path d="M74 36l13 5" stroke="#557fed" stroke-width="2.8" stroke-linecap="round" />
      <circle cx="99" cy="46" r="2" fill="#13b797" />
      <path stroke="#d7e4ff" stroke-width="2" d="M137 37v6m4-8v6m4-8v6" />
    </g>
    <path d="M90 24l18-7 18 7-18 7z" fill="#7399fd" />
    <path d="M101 24l7-3 7 3-7 3z" fill="white"/>
    <path d="M49 22h8m-4-4v8m114 0h6m-3-3v6" stroke="#91b3fb" stroke-linecap="round" />
  </svg>
</template>
