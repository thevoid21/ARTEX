"use client";

import * as React from "react";

import {
  type IconProps,
  type IconWeight,
  AppWindow as PhAppWindow,
  Archive as PhArchive,
  ArrowBendDownLeft as PhArrowBendDownLeft,
  ArrowClockwise as PhArrowClockwise,
  ArrowCounterClockwise as PhArrowCounterClockwise,
  ArrowDown as PhArrowDown,
  ArrowLeft as PhArrowLeft,
  ArrowLineUp as PhArrowLineUp,
  ArrowRight as PhArrowRight,
  ArrowsClockwise as PhArrowsClockwise,
  ArrowsDownUp as PhArrowsDownUp,
  ArrowUp as PhArrowUp,
  ArrowUpRight as PhArrowUpRight,
  ArrowUUpLeft as PhArrowUUpLeft,
  At as PhAt,
  Bell as PhBell,
  BellRinging as PhBellRinging,
  Books as PhBooks,
  Brain as PhBrain,
  Broadcast as PhBroadcast,
  Bug as PhBug,
  Buildings as PhBuildings,
  CaretDown as PhCaretDown,
  CaretLeft as PhCaretLeft,
  CaretRight as PhCaretRight,
  CaretUp as PhCaretUp,
  CaretUpDown as PhCaretUpDown,
  CellTower as PhCellTower,
  ChartBar as PhChartBar,
  ChatCircle as PhChatCircle,
  Check as PhCheck,
  CheckCircle as PhCheckCircle,
  CircleDashed as PhCircleDashed,
  CircleNotch as PhCircleNotch,
  ClipboardText as PhClipboardText,
  Clock as PhClock,
  ClockCounterClockwise as PhClockCounterClockwise,
  Code as PhCode,
  Coins as PhCoins,
  Columns as PhColumns,
  Compass as PhCompass,
  Copy as PhCopy,
  Cpu as PhCpu,
  Crosshair as PhCrosshair,
  DeviceMobile as PhDeviceMobile,
  DotsSixVertical as PhDotsSixVertical,
  DotsThree as PhDotsThree,
  DotsThreeVertical as PhDotsThreeVertical,
  DownloadSimple as PhDownloadSimple,
  Eraser as PhEraser,
  Eye as PhEye,
  File as PhFile,
  FilePlus as PhFilePlus,
  FileText as PhFileText,
  Flag as PhFlag,
  Flask as PhFlask,
  FloppyDisk as PhFloppyDisk,
  Folder as PhFolder,
  FolderOpen as PhFolderOpen,
  FolderPlus as PhFolderPlus,
  FolderSimple as PhFolderSimple,
  FunnelSimple as PhFunnelSimple,
  FunnelX as PhFunnelX,
  Gauge as PhGauge,
  Gear as PhGear,
  GearSix as PhGearSix,
  GitDiff as PhGitDiff,
  Globe as PhGlobe,
  Graph as PhGraph,
  Hand as PhHand,
  HardDrive as PhHardDrive,
  HardDrives as PhHardDrives,
  Info as PhInfo,
  Key as PhKey,
  Keyboard as PhKeyboard,
  Layout as PhLayout,
  Lightbulb as PhLightbulb,
  Lightning as PhLightning,
  LightningSlash as PhLightningSlash,
  Link as PhLink,
  LinkSimple as PhLinkSimple,
  ListBullets as PhListBullets,
  ListChecks as PhListChecks,
  MagnifyingGlass as PhMagnifyingGlass,
  Minus as PhMinus,
  Monitor as PhMonitor,
  Moon as PhMoon,
  type Icon as PhosphorIcon,
  Paperclip as PhPaperclip,
  PaperPlaneTilt as PhPaperPlaneTilt,
  Pause as PhPause,
  PencilSimple as PhPencilSimple,
  Play as PhPlay,
  Plugs as PhPlugs,
  PlugsConnected as PhPlugsConnected,
  Plus as PhPlus,
  Prohibit as PhProhibit,
  ProhibitInset as PhProhibitInset,
  Pulse as PhPulse,
  PushPin as PhPushPin,
  PushPinSlash as PhPushPinSlash,
  Question as PhQuestion,
  Robot as PhRobot,
  Scroll as PhScroll,
  ShareNetwork as PhShareNetwork,
  ShieldCheck as PhShieldCheck,
  ShieldWarning as PhShieldWarning,
  SidebarSimple as PhSidebarSimple,
  SignOut as PhSignOut,
  SlidersHorizontal as PhSlidersHorizontal,
  SortAscending as PhSortAscending,
  SortDescending as PhSortDescending,
  Sparkle as PhSparkle,
  Square as PhSquare,
  SquaresFour as PhSquaresFour,
  Stack as PhStack,
  Star as PhStar,
  Sun as PhSun,
  Tag as PhTag,
  Target as PhTarget,
  TerminalWindow as PhTerminalWindow,
  Trash as PhTrash,
  UploadSimple as PhUploadSimple,
  User as PhUser,
  Warning as PhWarning,
  WarningCircle as PhWarningCircle,
  WifiSlash as PhWifiSlash,
  Wrench as PhWrench,
  X as PhX,
  XCircle as PhXCircle,
} from "@phosphor-icons/react";

// The icons ARTEX draws, in Phosphor duotone. Every file imports icons from here, by the names it already used
// (Bug and BugIcon, ChevronDown and ChevronDownIcon, and so on), so changing the icon set, or one icon, is a change
// to this file only. The name on the left is the call-site name; the Phosphor icon behind it is in the adapt() call.
//
// Sizing and color work as before: the default size is 24 (a size-* class still wins), and the color follows the text
// color. Phosphor draws its own stroke, so a strokeWidth prop is accepted and ignored.

export type AppIconProps = Omit<React.ComponentPropsWithoutRef<"svg">, "ref" | "color"> &
  Pick<IconProps, "color" | "mirrored"> & {
    size?: number | string;
    weight?: IconWeight;
    strokeWidth?: number | string;
    absoluteStrokeWidth?: boolean;
  };

export type AppIcon = React.ForwardRefExoticComponent<AppIconProps & React.RefAttributes<SVGSVGElement>>;

function adapt(Icon: PhosphorIcon, name: string, defaultWeight: IconWeight = "duotone"): AppIcon {
  const Adapted = React.forwardRef<SVGSVGElement, AppIconProps>(function AdaptedIcon(
    {
      size = 24,
      weight = defaultWeight,
      strokeWidth: _strokeWidth,
      absoluteStrokeWidth: _absoluteStrokeWidth,
      ...props
    },
    ref,
  ) {
    return <Icon ref={ref} size={size} weight={weight} {...props} />;
  });
  Adapted.displayName = name;
  return Adapted;
}

const Activity = adapt(PhPulse, "Activity");
const AlertCircle = adapt(PhWarningCircle, "AlertCircle");
const AlertTriangle = adapt(PhWarning, "AlertTriangle");
const AppWindow = adapt(PhAppWindow, "AppWindow");
const Archive = adapt(PhArchive, "Archive");
const ArrowDown = adapt(PhArrowDown, "ArrowDown");
const ArrowDownWideNarrow = adapt(PhSortDescending, "ArrowDownWideNarrow");
const ArrowLeft = adapt(PhArrowLeft, "ArrowLeft");
const ArrowRight = adapt(PhArrowRight, "ArrowRight");
const ArrowUp = adapt(PhArrowUp, "ArrowUp");
const ArrowUpDown = adapt(PhArrowsDownUp, "ArrowUpDown");
const ArrowUpNarrowWide = adapt(PhSortAscending, "ArrowUpNarrowWide");
const ArrowUpRight = adapt(PhArrowUpRight, "ArrowUpRight");
const ArrowUpToLine = adapt(PhArrowLineUp, "ArrowUpToLine");
const AtSign = adapt(PhAt, "AtSign");
const Ban = adapt(PhProhibit, "Ban");
const BarChart3 = adapt(PhChartBar, "BarChart3");
const Bell = adapt(PhBell, "Bell");
const BellRing = adapt(PhBellRinging, "BellRing");
const Bot = adapt(PhRobot, "Bot");
const Brain = adapt(PhBrain, "Brain");
const Bug = adapt(PhBug, "Bug");
const Building = adapt(PhBuildings, "Building");
const Building2 = adapt(PhBuildings, "Building2");
const Check = adapt(PhCheck, "Check");
const CheckCircle2 = adapt(PhCheckCircle, "CheckCircle2");
const ChevronDown = adapt(PhCaretDown, "ChevronDown");
const ChevronLeft = adapt(PhCaretLeft, "ChevronLeft");
const ChevronRight = adapt(PhCaretRight, "ChevronRight");
const ChevronUp = adapt(PhCaretUp, "ChevronUp");
const ChevronsUpDown = adapt(PhCaretUpDown, "ChevronsUpDown");
const CircleAlert = adapt(PhWarningCircle, "CircleAlert");
const CircleCheck = adapt(PhCheckCircle, "CircleCheck");
const CircleDashed = adapt(PhCircleDashed, "CircleDashed");
const CircleSlash = adapt(PhProhibitInset, "CircleSlash");
const CircleX = adapt(PhXCircle, "CircleX");
const ClipboardList = adapt(PhClipboardText, "ClipboardList");
const Clock = adapt(PhClock, "Clock");
const Code2 = adapt(PhCode, "Code2");
const Coins = adapt(PhCoins, "Coins");
const Columns3 = adapt(PhColumns, "Columns3");
const Compass = adapt(PhCompass, "Compass");
const Copy = adapt(PhCopy, "Copy");
const Cpu = adapt(PhCpu, "Cpu");
const Crosshair = adapt(PhCrosshair, "Crosshair");
const Download = adapt(PhDownloadSimple, "Download");
const EllipsisVertical = adapt(PhDotsThreeVertical, "EllipsisVertical");
const Eraser = adapt(PhEraser, "Eraser");
const Eye = adapt(PhEye, "Eye");
const File = adapt(PhFile, "File");
const FilePlus = adapt(PhFilePlus, "FilePlus");
const FileText = adapt(PhFileText, "FileText");
const FilterX = adapt(PhFunnelX, "FilterX");
const Flag = adapt(PhFlag, "Flag");
const FlaskConical = adapt(PhFlask, "FlaskConical");
const Folder = adapt(PhFolder, "Folder");
const FolderInput = adapt(PhFolderSimple, "FolderInput");
const FolderOpen = adapt(PhFolderOpen, "FolderOpen");
const FolderPlus = adapt(PhFolderPlus, "FolderPlus");
const FolderSync = adapt(PhArrowsClockwise, "FolderSync");
const Gauge = adapt(PhGauge, "Gauge");
const GitCompare = adapt(PhGitDiff, "GitCompare");
const Globe = adapt(PhGlobe, "Globe");
const GripVertical = adapt(PhDotsSixVertical, "GripVertical");
const Hand = adapt(PhHand, "Hand");
const HardDrive = adapt(PhHardDrive, "HardDrive");
const History = adapt(PhClockCounterClockwise, "History");
const Info = adapt(PhInfo, "Info");
const KeyRound = adapt(PhKey, "KeyRound");
const Keyboard = adapt(PhKeyboard, "Keyboard");
const Layers = adapt(PhStack, "Layers");
const LayoutDashboard = adapt(PhSquaresFour, "LayoutDashboard");
const LayoutTemplate = adapt(PhLayout, "LayoutTemplate");
const Library = adapt(PhBooks, "Library");
const Lightbulb = adapt(PhLightbulb, "Lightbulb");
const Link = adapt(PhLink, "Link");
const Link2 = adapt(PhLinkSimple, "Link2");
const ListChecks = adapt(PhListChecks, "ListChecks");
const ListFilter = adapt(PhFunnelSimple, "ListFilter");
const ListTodo = adapt(PhListBullets, "ListTodo");
const Loader2 = adapt(PhCircleNotch, "Loader2");
const LogOut = adapt(PhSignOut, "LogOut");
const MessageCircleQuestion = adapt(PhQuestion, "MessageCircleQuestion");
const MessageSquare = adapt(PhChatCircle, "MessageSquare");
const Minus = adapt(PhMinus, "Minus");
const Monitor = adapt(PhMonitor, "Monitor");
const Moon = adapt(PhMoon, "Moon");
const MoreHorizontal = adapt(PhDotsThree, "MoreHorizontal");
const Network = adapt(PhGraph, "Network");
const OctagonX = adapt(PhXCircle, "OctagonX");
const PanelLeft = adapt(PhSidebarSimple, "PanelLeft");
const Paperclip = adapt(PhPaperclip, "Paperclip");
const Pause = adapt(PhPause, "Pause");
const Pencil = adapt(PhPencilSimple, "Pencil");
const Pin = adapt(PhPushPin, "Pin");
const PinOff = adapt(PhPushPinSlash, "PinOff");
const Play = adapt(PhPlay, "Play");
const Plug = adapt(PhPlugs, "Plug");
const PlugZap = adapt(PhPlugsConnected, "PlugZap");
const Plus = adapt(PhPlus, "Plus");
const Radio = adapt(PhBroadcast, "Radio");
const RadioTower = adapt(PhCellTower, "RadioTower");
const RefreshCw = adapt(PhArrowsClockwise, "RefreshCw");
const RotateCcw = adapt(PhArrowCounterClockwise, "RotateCcw");
const RotateCw = adapt(PhArrowClockwise, "RotateCw");
const Save = adapt(PhFloppyDisk, "Save");
const ScrollText = adapt(PhScroll, "ScrollText");
const Search = adapt(PhMagnifyingGlass, "Search");
const Send = adapt(PhPaperPlaneTilt, "Send");
const Server = adapt(PhHardDrives, "Server");
const Settings = adapt(PhGear, "Settings");
const Settings2 = adapt(PhGearSix, "Settings2");
const ShieldAlert = adapt(PhShieldWarning, "ShieldAlert");
const ShieldCheck = adapt(PhShieldCheck, "ShieldCheck");
const SlidersHorizontal = adapt(PhSlidersHorizontal, "SlidersHorizontal");
const Smartphone = adapt(PhDeviceMobile, "Smartphone");
const Sparkles = adapt(PhSparkle, "Sparkles");
const Square = adapt(PhSquare, "Square");
const Star = adapt(PhStar, "Star", "fill");
const Sun = adapt(PhSun, "Sun");
const Tags = adapt(PhTag, "Tags");
const Target = adapt(PhTarget, "Target");
const Terminal = adapt(PhTerminalWindow, "Terminal");
const Trash = adapt(PhTrash, "Trash");
const Trash2 = adapt(PhTrash, "Trash2");
const TriangleAlert = adapt(PhWarning, "TriangleAlert");
const Undo = adapt(PhArrowUUpLeft, "Undo");
const Undo2 = adapt(PhArrowUUpLeft, "Undo2");
const Upload = adapt(PhUploadSimple, "Upload");
const User = adapt(PhUser, "User");
const Waypoints = adapt(PhShareNetwork, "Waypoints");
const WifiOff = adapt(PhWifiSlash, "WifiOff");
const WrapText = adapt(PhArrowBendDownLeft, "WrapText");
const Wrench = adapt(PhWrench, "Wrench");
const X = adapt(PhX, "X");
const Zap = adapt(PhLightning, "Zap");
const ZapOff = adapt(PhLightningSlash, "ZapOff");

export {
  Activity,
  Activity as ActivityIcon,
  AlertCircle as AlertCircleIcon,
  AlertTriangle,
  AlertTriangle as AlertTriangleIcon,
  AppWindow,
  Archive as ArchiveIcon,
  ArrowDown as ArrowDownIcon,
  ArrowDownWideNarrow as ArrowDownWideNarrowIcon,
  ArrowLeft as ArrowLeftIcon,
  ArrowRight as ArrowRightIcon,
  ArrowUp as ArrowUpIcon,
  ArrowUpDown as ArrowUpDownIcon,
  ArrowUpNarrowWide as ArrowUpNarrowWideIcon,
  ArrowUpRight as ArrowUpRightIcon,
  ArrowUpToLine as ArrowUpToLineIcon,
  AtSign as AtSignIcon,
  Ban,
  Ban as BanIcon,
  BarChart3 as BarChart3Icon,
  Bell as BellIcon,
  BellRing,
  Bot,
  Bot as BotIcon,
  Brain,
  Brain as BrainIcon,
  Bug,
  Bug as BugIcon,
  Building as BuildingIcon,
  Building2,
  Check,
  Check as CheckIcon,
  CheckCircle2 as CheckCircle2Icon,
  ChevronDown,
  ChevronDown as ChevronDownIcon,
  ChevronLeft as ChevronLeftIcon,
  ChevronRight,
  ChevronRight as ChevronRightIcon,
  ChevronsUpDown,
  ChevronUp as ChevronUpIcon,
  CircleAlert as CircleAlertIcon,
  CircleCheck as CircleCheckIcon,
  CircleDashed as CircleDashedIcon,
  CircleSlash as CircleSlashIcon,
  CircleX as CircleXIcon,
  ClipboardList,
  ClipboardList as ClipboardListIcon,
  Clock as ClockIcon,
  Code2 as Code2Icon,
  Coins as CoinsIcon,
  Columns3 as Columns3Icon,
  Compass,
  Compass as CompassIcon,
  Copy as CopyIcon,
  Cpu as CpuIcon,
  Crosshair as CrosshairIcon,
  Download as DownloadIcon,
  EllipsisVertical,
  Eraser as EraserIcon,
  Eye as EyeIcon,
  File as FileIcon,
  FilePlus as FilePlusIcon,
  FileText as FileTextIcon,
  FilterX as FilterXIcon,
  Flag,
  Flag as FlagIcon,
  FlaskConical,
  FlaskConical as FlaskConicalIcon,
  Folder as FolderIcon,
  FolderInput as FolderInputIcon,
  FolderOpen,
  FolderOpen as FolderOpenIcon,
  FolderPlus as FolderPlusIcon,
  FolderSync,
  Gauge as GaugeIcon,
  GitCompare as GitCompareIcon,
  Globe,
  Globe as GlobeIcon,
  GripVertical as GripVerticalIcon,
  Hand as HandIcon,
  HardDrive as HardDriveIcon,
  History as HistoryIcon,
  Info as InfoIcon,
  Keyboard as KeyboardIcon,
  KeyRound,
  KeyRound as KeyRoundIcon,
  Layers,
  Layers as LayersIcon,
  LayoutDashboard,
  LayoutTemplate as LayoutTemplateIcon,
  Library as LibraryIcon,
  Lightbulb,
  Lightbulb as LightbulbIcon,
  Link as LinkIcon,
  Link2,
  ListChecks as ListChecksIcon,
  ListFilter as ListFilterIcon,
  ListTodo,
  Loader2 as Loader2Icon,
  LogOut,
  MessageCircleQuestion as MessageCircleQuestionIcon,
  MessageSquare,
  Minus as MinusIcon,
  Monitor,
  Moon,
  MoreHorizontal as MoreHorizontalIcon,
  Network,
  Network as NetworkIcon,
  OctagonX as OctagonXIcon,
  PanelLeft as PanelLeftIcon,
  Paperclip as PaperclipIcon,
  Pause as PauseIcon,
  Pencil as PencilIcon,
  Pin as PinIcon,
  PinOff as PinOffIcon,
  Play as PlayIcon,
  Plug,
  PlugZap as PlugZapIcon,
  Plus as PlusIcon,
  Radio,
  Radio as RadioIcon,
  RadioTower as RadioTowerIcon,
  RefreshCw,
  RefreshCw as RefreshCwIcon,
  RotateCcw as RotateCcwIcon,
  RotateCw as RotateCwIcon,
  Save as SaveIcon,
  ScrollText,
  Search,
  Search as SearchIcon,
  Send,
  Send as SendIcon,
  Server,
  Server as ServerIcon,
  Settings,
  Settings2,
  Settings2 as Settings2Icon,
  ShieldAlert,
  ShieldAlert as ShieldAlertIcon,
  ShieldCheck,
  ShieldCheck as ShieldCheckIcon,
  SlidersHorizontal as SlidersHorizontalIcon,
  Smartphone as SmartphoneIcon,
  Sparkles,
  Square,
  Square as SquareIcon,
  Star as StarIcon,
  Sun,
  Tags as TagsIcon,
  Target,
  Target as TargetIcon,
  Terminal,
  Terminal as TerminalIcon,
  Trash as TrashIcon,
  Trash2 as Trash2Icon,
  TriangleAlert as TriangleAlertIcon,
  Undo as UndoIcon,
  Undo2 as Undo2Icon,
  Upload as UploadIcon,
  User as UserIcon,
  Waypoints,
  WifiOff as WifiOffIcon,
  WrapText as WrapTextIcon,
  Wrench,
  X,
  X as XIcon,
  Zap as ZapIcon,
  ZapOff as ZapOffIcon,
};
