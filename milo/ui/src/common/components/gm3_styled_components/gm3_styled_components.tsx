// Copyright 2025 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Import base MUI components and props types
import MuiAccordion, { AccordionProps } from '@mui/material/Accordion';
import MuiAccordionDetails from '@mui/material/AccordionDetails';
import MuiAccordionSummary, {
  AccordionSummaryProps,
  accordionSummaryClasses,
} from '@mui/material/AccordionSummary';
import Button, { ButtonProps } from '@mui/material/Button';
import Chip, { ChipProps } from '@mui/material/Chip';
import Divider from '@mui/material/Divider';
import IconButton from '@mui/material/IconButton';
import Link from '@mui/material/Link';
import Paper, { PaperProps } from '@mui/material/Paper';
import Tab from '@mui/material/Tab';
import Tabs, { TabsProps } from '@mui/material/Tabs';
import Toolbar from '@mui/material/Toolbar';
import Typography from '@mui/material/Typography';
import { styled } from '@mui/material/styles';

import {
  RoutedTab,
  RoutedTabProps,
  RoutedTabs,
} from '@/generic_libs/components/routed_tabs';

export const StyledIconButton = styled(IconButton)(() => ({
  color: 'var(--gm3-color-on-surface-variant)',
})) as typeof IconButton;

export const StyledVerticalDivider = styled(Divider)(() => ({
  borderColor: 'var(--gm3-color-outline-variant)',
})) as typeof Divider;

export const StyledAppBarText = styled(Typography)(() => ({
  fontWeight: 500,
  fontSize: '22px',
  lineHeight: '28px',
  color: 'var(--gm3-color-on-surface-variant)',
})) as typeof Typography;

export const StyledAppBarLink = styled(Link)(() => ({
  fontWeight: 500,
  fontSize: '22px',
  lineHeight: '28px',
  color: 'var(--gm3-color-on-surface-variant)',
})) as typeof Link;

export const StyledToolbar = styled(Toolbar)(({ theme }) => ({
  minHeight: '64px',
  paddingLeft: theme.spacing(3),
  paddingRight: theme.spacing(3),
})) as typeof Toolbar;

/**
 * StyledCard: A general purpose container based on Paper/Card.
 * Uses surface background, outline border, and standard padding/radius.
 */
export const StyledCard = styled(Paper)({
  padding: '24px',
  background: 'var(--gm3-color-surface)',
  border: '1px solid var(--gm3-color-outline-variant)',
  borderRadius: '8px',
  boxShadow: 'none',
}) as typeof Paper;

/**
 * StyledTabs: Wrapper for MUI Tabs. Applies bottom border.
 */
export const StyledTabs = styled(Tabs)({
  minHeight: '32px',
  borderBottom: '1px solid var(--gm3-color-outline-variant)',
  '& .MuiTabs-indicator': {
    height: '3px',
    backgroundColor: 'var(--gm3-color-primary)',
  },
}) as typeof Tabs;

/**
 * StyledTab: Wrapper for MUI Tab. Applies font styles and colors.
 */
export const StyledTab = styled(Tab)({
  minHeight: '32px',
  padding: '0px 12px',
  textTransform: 'none',
  fontFamily: 'var(--gm3-font-family-robot)',
  fontSize: '16px',
  fontWeight: 500,
  lineHeight: '20px',
  letterSpacing: '0.25px',
  color: 'var(--gm3-color-on-surface-variant)',
  '&.Mui-selected': {
    color: 'var(--gm3-color-primary)',
  },
  '&.Mui-focusVisible': {
    backgroundColor: 'rgba(26, 115, 232, 0.1)',
  },
}) as typeof Tab;

/**
 * StyledAccordion: Base Accordion container using MUI example pattern.
 */
export const StyledAccordion = styled((props: AccordionProps) => (
  <MuiAccordion disableGutters elevation={0} {...props} />
))({
  background: 'var(--gm3-color-surface)',
  border: '1px solid var(--gm3-color-outline-variant)',
  borderRadius: '8px',
  boxShadow: 'none',

  '&::before': {
    display: 'none',
  },
  '&.Mui-expanded': {
    margin: 0,
  },
  '& .MuiCollapse-root': {
    borderBottomLeftRadius: '8px',
    borderBottomRightRadius: '8px',
  },
});

/**
 * StyledAccordionSummary: Accordion header area using MUI example pattern.
 */
export const StyledAccordionSummary = styled((props: AccordionSummaryProps) => (
  <MuiAccordionSummary {...props} />
))({
  minHeight: '28px',
  padding: '16px',
  color: 'var(--gm3-color-on-surface-strong)',

  [`& .${accordionSummaryClasses.expandIconWrapper} .MuiSvgIcon-root`]: {
    color: 'var(--gm3-color-on-surface-variant)',
  },

  [`& .${accordionSummaryClasses.content}`]: {
    margin: '0px',
  },

  borderTopLeftRadius: '8px',
  borderTopRightRadius: '8px',
  '&.Mui-expanded': {
    minHeight: '28px',
    borderBottomLeftRadius: 0,
    borderBottomRightRadius: 0,
  },
});

/**
 * StyledAccordionDetails: Accordion content area.
 * Simpler pattern seems okay here based on MUI example and previous tests.
 */
export const StyledAccordionDetails = styled(MuiAccordionDetails)({
  padding: '16px',
}) as typeof MuiAccordionDetails;

/**
 * StyledChip: A generic Chip component based on Figma styles.
 * Defaults to size="small" and variant="filled".
 * Use the `color` prop ("primary", "error", "success", "warning", "default")
 * to control background and icon color combinations.
 */
export const StyledChip = styled((props: ChipProps) => (
  // Set default size and variant here
  <Chip size="small" variant="filled" {...props} />
))({
  borderRadius: '4px',
  height: '20px',

  [`& .MuiChip-labelSmall`]: {
    fontFamily: 'var(--gm3-font-family-robot)',
    fontWeight: 400,
    fontSize: '12px',
    lineHeight: '16px',
    letterSpacing: '0.3px',
    color: 'var(--gm3-color-on-surface-medium)',
    paddingLeft: '8px',
    paddingRight: '8px',
  },

  [`& .MuiChip-iconSmall`]: {
    fontSize: '16px',
    marginLeft: '4px',
    marginRight: '-4px',

    color: 'var(--gm3-color-on-surface-variant)',
  },

  // --- Color Overrides ---
  // Default (Grey)
  '&.MuiChip-colorDefault': {
    backgroundColor: 'var(--gm3-color-surface-container)',
  },
  // Primary (Blue)
  '&.MuiChip-colorPrimary': {
    backgroundColor: 'var(--gm3-color-primary-container)',
    [`& .MuiChip-iconSmall`]: {
      color: 'var(--gm3-color-primary)',
    },
  },
  // Error (Red)
  '&.MuiChip-colorError': {
    backgroundColor: 'var(--gm3-color-error-container)',
    [`& .MuiChip-iconSmall`]: {
      color: 'var(--gm3-color-error)',
    },
  },
  // Success (Green)
  '&.MuiChip-colorSuccess': {
    backgroundColor: 'var(--gm3-color-success-container)',
    [`& .MuiChip-iconSmall`]: {
      color: 'var(--gm3-color-success)',
    },
  },
  // Warning (Yellow)
  '&.MuiChip-colorWarning': {
    backgroundColor: 'var(--gm3-color-warning-container)',
    [`& .MuiChip-iconSmall`]: {
      color: 'var(--gm3-color-warning-dark)',
    },
  },
});

export const StyledOutlinedButton = styled((props: ButtonProps) => (
  <Button variant="outlined" {...props} />
))({
  padding: '3px 11px',
  height: '24px',
  background: 'var(--gm3-color-surface)',
  border: '1px solid var(--gm3-color-outline-variant)',
  borderRadius: '4px',
  textTransform: 'none',
  color: 'var(--gm3-color-primary)',
  fontFamily: 'var(--gm3-font-family-robot)',
  fontWeight: 500,
  fontSize: '14px',
  lineHeight: '16px',
  letterSpacing: '0.25px',
  gap: '4px',
  '&:hover': {
    background: 'rgb(from var(--gm3-color-primary) r g b / 0.08)',
    borderColor: 'var(--gm3-color-outline-variant)',
  },
  '& .MuiButton-startIcon .MuiSvgIcon-root, & .MuiButton-endIcon .MuiSvgIcon-root':
    {
      fontSize: '16px',
      color: 'var(--gm3-color-primary)',
    },
});

interface StyledActionBlockProps extends PaperProps {
  severity?: 'primary' | 'warning' | 'error' | 'success' | 'info';
}
export const StyledActionBlock = styled(Paper, {
  shouldForwardProp: (prop) => prop !== 'severity',
})<StyledActionBlockProps>(({ severity = 'primary' }) => ({
  padding: '16px',
  borderRadius: '8px',
  display: 'flex',
  flexDirection: 'row',
  alignItems: 'flex-start',
  gap: '10px',
  boxShadow: 'none',
  ...(severity === 'primary' && {
    background: 'var(--gm3-color-primary-container)',
    '& .MuiSvgIcon-root': {
      color: 'var(--gm3-color-primary)',
    },
    '& .MuiTypography-root, & .MuiLink-root': {
      color: 'var(--gm3-color-primary)',
      fontWeight: 700,
      fontSize: '16px',
      lineHeight: '24px',
      letterSpacing: '0.1px',
    },
  }),
  ...(severity === 'warning' && {
    background: 'var(--gm3-color-warning-container)',
    '& .MuiSvgIcon-root': {
      color: 'var(--gm3-color-warning-dark)',
    },
    '& .MuiTypography-root, & .MuiLink-root': {
      color: 'var(--gm3-color-warning)',
      fontWeight: 700,
      fontSize: '16px',
      lineHeight: '24px',
      letterSpacing: '0.1px',
    },
  }),
  ...(severity === 'error' && {
    background: 'var(--gm3-color-error-container)',
    '& .MuiSvgIcon-root': {
      color: 'var(--gm3-color-error)',
    },
    '& .MuiTypography-root, & .MuiLink-root': {
      color: 'var(--gm3-color-error)',
      fontWeight: 700,
      fontSize: '16px',
      lineHeight: '24px',
      letterSpacing: '0.1px',
    },
  }),

  '& .MuiSvgIcon-root': {
    width: '24px',
    height: '24px',
    marginTop: '0px',
  },
  '& .MuiTypography-root, & .MuiLink-root': {
    flexGrow: 1,
  },
}));

export const StyledRoutedTabs = styled(RoutedTabs)<Omit<TabsProps, 'value'>>({
  minHeight: '32px',
  borderBottom: '1px solid var(--gm3-color-outline-variant)',
  '& .MuiTabs-indicator': {
    height: '3px',
    backgroundColor: 'var(--gm3-color-primary)',
  },
  '& .MuiTabs-scroller': {},
});

export const StyledRoutedTab = styled(RoutedTab)<RoutedTabProps>({
  minHeight: '32px',
  padding: '0px 12px',
  textTransform: 'none',
  fontFamily: 'var(--gm3-font-family-robot)',
  fontSize: '16px',
  fontWeight: 500,
  lineHeight: '20px',
  letterSpacing: '0.25px',
  color: 'var(--gm3-color-on-surface-variant)',
  '&.Mui-selected': {
    color: 'var(--gm3-color-primary)',
  },
  '&.Mui-focusVisible': {
    backgroundColor: 'rgba(26, 115, 232, 0.1)',
  },
});
