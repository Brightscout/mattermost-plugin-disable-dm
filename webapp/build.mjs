import {build} from 'esbuild';

// Mattermost provides React as a global. The plugin must use the same copy.
const globals = {react: 'React'};

await build({
    entryPoints: ['src/index.tsx'],
    outfile: 'dist/main.js',
    bundle: true,
    minify: true,
    format: 'iife',
    target: 'es2022',
    jsx: 'transform',
    loader: {'.css': 'text'},
    logLevel: 'info',
    plugins: [{
        name: 'mattermost-globals',
        setup(b) {
            b.onResolve({filter: /^react$/}, ({path}) => ({path, namespace: 'global'}));
            b.onLoad({filter: /.*/, namespace: 'global'}, ({path}) => ({contents: `module.exports = window.${globals[path]};`}));
        },
    }],
});
