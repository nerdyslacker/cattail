import lodash from 'lodash'

const { merge } = lodash

export const themePresets = [
    { value: 'default', label: 'Default' },
    { value: 'catppuccin', label: 'Catppuccin' },
    { value: 'everforest', label: 'Everforest' },
    { value: 'github', label: 'GitHub' },
    { value: 'gruvbox', label: 'Gruvbox' },
    { value: 'one-dark', label: 'One Dark' },
    { value: 'dracula', label: 'Dracula' },
    { value: 'sepia', label: 'Sepia' },
    { value: 'nord', label: 'Nord' },
    { value: 'material', label: 'Material' },
]

const presetPalettes = {
    catppuccin: {
        light: ['#e6e9ef', '#eff1f5', '#dce0e8', '#bcc0cc', '#6c6f85', '#4c4f69', '#1e66f5'],
        dark: ['#181825', '#1e1e2e', '#313244', '#45475a', '#a6adc8', '#cdd6f4', '#89b4fa'],
    },
    everforest: {
        light: ['#f3ead3', '#fdf6e3', '#e5dfc5', '#bdc3af', '#829181', '#5c6a72', '#8da101'],
        dark: ['#272e33', '#2d353b', '#343f44', '#475258', '#9da9a0', '#d3c6aa', '#a7c080'],
    },
    github: {
        light: ['#f6f8fa', '#ffffff', '#f3f4f6', '#d0d7de', '#57606a', '#1f2328', '#0969da'],
        dark: ['#0d1117', '#161b22', '#21262d', '#30363d', '#8b949e', '#e6edf3', '#58a6ff'],
    },
    gruvbox: {
        light: ['#ebdbb2', '#fbf1c7', '#d5c4a1', '#bdae93', '#7c6f64', '#3c3836', '#b57614'],
        dark: ['#1d2021', '#282828', '#3c3836', '#504945', '#a89984', '#ebdbb2', '#fabd2f'],
    },
    'one-dark': {
        light: ['#e5e5e6', '#fafafa', '#eaeaeb', '#c8c8c9', '#696c77', '#383a42', '#4078f2'],
        dark: ['#21252b', '#282c34', '#2f343f', '#3e4451', '#abb2bf', '#d7dae0', '#61afef'],
    },
    dracula: {
        light: ['#eeeef4', '#f8f8f2', '#e2e2ea', '#c8c8d2', '#6272a4', '#282a36', '#7c3aed'],
        dark: ['#21222c', '#282a36', '#343746', '#44475a', '#b6b8cc', '#f8f8f2', '#bd93f9'],
    },
    sepia: {
        light: ['#eee8d5', '#fdf6e3', '#e7dec6', '#c8bfa7', '#7c7464', '#433e35', '#b26618'],
        dark: ['#241f1a', '#302820', '#3b3127', '#544638', '#b5a58c', '#eadfca', '#d99a52'],
    },
    nord: {
        light: ['#e5e9f0', '#eceff4', '#d8dee9', '#b8c2d1', '#5e6d82', '#2e3440', '#5e81ac'],
        dark: ['#242933', '#2e3440', '#3b4252', '#4c566a', '#aeb8c8', '#eceff4', '#88c0d0'],
    },
    material: {
        light: ['#eceff1', '#ffffff', '#e3e7e9', '#c5cbd0', '#607d8b', '#263238', '#1976d2'],
        dark: ['#1b1f22', '#263238', '#303c42', '#455a64', '#b0bec5', '#eceff1', '#42a5f5'],
    },
}

export const themePresetPalette = (preset, dark) => {
    const colors = presetPalettes[preset]?.[dark ? 'dark' : 'light']
    if (!colors) return null
    const [background, panel, hover, border, muted, text, accent] = colors
    return { background, panel, hover, border, muted, text, accent }
}

export const themePresetOverrides = (preset, dark) => {
    const palette = themePresetPalette(preset, dark)
    if (!palette) return {}
    return {
        common: {
            primaryColor: palette.accent,
            primaryColorHover: palette.accent,
            primaryColorPressed: palette.accent,
            primaryColorSuppl: palette.accent,
            bodyColor: palette.background,
            cardColor: palette.panel,
            modalColor: palette.panel,
            popoverColor: palette.panel,
            tableColor: palette.panel,
            inputColor: palette.panel,
            actionColor: palette.hover,
            hoverColor: palette.hover,
            borderColor: palette.hover,
            dividerColor: palette.hover,
            textColorBase: palette.text,
            textColor1: palette.text,
            textColor2: palette.text,
            textColor3: palette.muted,
            placeholderColor: palette.muted,
            tabColor: palette.panel,
        },
        Card: { colorEmbedded: palette.background },
    }
}

/**
 *
 * @type import('naive-ui').GlobalThemeOverrides
 */
export const themeOverrides = {
    common: {
        primaryColor: '#1f276c',
        primaryColorHover: '#5887be',
        primaryColorPressed: '#1f277d',
        primaryColorSuppl: '#5887be',
        borderRadius: '4px',
        borderRadiusSmall: '3px',
        heightMedium: '32px',
        lineHeight: 1.5,
        scrollbarWidth: '8px',
        tabColor: '#FFFFFF',
    },
    Button: {
        heightMedium: '32px',
        paddingSmall: '0 8px',
        paddingMedium: '0 12px',
    },
    Tag: {
        borderRadius: '4px',
        heightLarge: '32px',
    },
    Input: {
        heightMedium: '32px',
    },
    Tabs: {
        tabGapSmallCard: '2px',
        tabGapMediumCard: '2px',
        tabGapLargeCard: '2px',
        tabFontWeightActive: 450,
    },
    Card: {
        colorEmbedded: '#FAFAFA',
    },
    Form: {
        labelFontSizeTopSmall: '12px',
        labelFontSizeTopMedium: '13px',
        labelFontSizeTopLarge: '13px',
        labelHeightSmall: '18px',
        labelHeightMedium: '18px',
        labelHeightLarge: '18px',
        labelPaddingVertical: '0 0 5px 2px',
        feedbackHeightSmall: '18px',
        feedbackHeightMedium: '18px',
        feedbackHeightLarge: '20px',
        feedbackFontSizeSmall: '11px',
        feedbackFontSizeMedium: '12px',
        feedbackFontSizeLarge: '12px',
        labelTextColor: 'rgb(113,120,128)',
        labelFontWeight: '450',
    },
    Radio: {
        buttonColorActive: '#1f276f',
        buttonTextColorActive: '#FFF',
    },
    DataTable: {
        thPaddingSmall: '6px 8px',
        tdPaddingSmall: '6px 8px',
    },
    Dropdown: {
        borderRadius: '5px',
        optionIconSizeMedium: '18px',
        padding: '6px 2px',
        optionColorHover: '#1f276c',
        optionTextColorHover: '#FFF',
        optionHeightMedium: '28px',
    },
    Divider: {
        color: '#AAAAAB',
    },
}

/**
 *
 * @type import('naive-ui').GlobalThemeOverrides
 */
const _darkThemeOverrides = {
    common: {
        primaryColor: '#eeb866',
        primaryColorHover: '#ce9b4e',
        primaryColorPressed: '#eeb869',
        primaryColorSuppl: '#ce9b4e',
        bodyColor: '#101014',
        tabColor: '#101014', //#18181C
        // borderColor: '#262629',
    },
    Tree: {
        nodeTextColor: '#CECED0',
    },
    Card: {
        // colorEmbedded: '#212121',
    },
    Radio: {
        buttonColorActive: '#eeb867',
        buttonTextColorActive: '#FFF',
    },
    Dropdown: {
        // color: '#272727',
        optionColorHover: '#eeb866',
    },
    Popover: {
        // color: '#2C2C32',
    },
}

export const darkThemeOverrides = merge({}, themeOverrides, _darkThemeOverrides)
